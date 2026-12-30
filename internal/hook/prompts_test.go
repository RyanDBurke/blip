package hook

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/RyanDBurke/blip/internal/session"
)

// ev is a hook event's JSON, with its own fields (each starting with a comma)
// after the common ones. agent is "" for the main conversation.
func ev(name, agent, fields string) string {
	if agent != "" {
		agent = `,"agent_id":"` + agent + `","agent_type":"general-purpose"`
	}
	return `{"session_id":"` + testID + `","transcript_path":"C:\\t.jsonl","cwd":"C:\\work"` + agent +
		`,"hook_event_name":"` + name + `"` + fields + `}`
}

func tool(name, input string) string {
	return `,"tool_name":"` + name + `","tool_input":{"x":"` + input + `"}`
}

// ran is a finished tool's fields; ask is the matching prompt's.
func ran(input string) string { return tool("Bash", input) + `,"tool_response":{},"tool_use_id":"t"` }
func ask(input string) string { return tool("Bash", input) }

// failedRun is a failed tool's fields.
func failedRun(input string) string { return tool("Bash", input) + `,"error":"Exit code 1"` }

func background(types ...string) string {
	var tasks []string
	for _, ty := range types {
		tasks = append(tasks, `{"id":"x","type":"`+ty+`","status":"running"}`)
	}
	return `,"background_tasks":[` + strings.Join(tasks, ",") + `]`
}

func notification(kind string) string {
	return `,"message":"Claude needs your permission","notification_type":"` + kind + `"`
}

const (
	batch    = `,"tool_calls":[]`
	compact  = `,"source":"compact"`
	apiError = `,"error":"unknown","last_assistant_message":"API Error"`
)

// A step is one event and the state it should leave. Events start a second
// apart in the order listed, unless at says when.
type step struct {
	event string
	want  session.State
	at    float64 // seconds; 0 = the step's place in the list, from 1
}

// Whole sequences of events, in the order Claude Code sends them.
func TestSequences(t *testing.T) {
	const needs, working, done, ready = session.Needs, session.Working, session.Done, session.Ready
	const stopped, failed = session.Stopped, session.Failed
	tests := []struct {
		name  string
		steps []step
	}{
		{"a parallel tool finishes while a prompt waits", []step{
			{event: ev("PermissionRequest", "", ask("a")), want: needs},
			{event: ev("PostToolUse", "", ran("other")), want: needs},
			{event: ev("PostToolUse", "", ran("a")), want: working},
		}},
		{"a subagent's tool finishes while a prompt waits", []step{
			{event: ev("PermissionRequest", "", ask("a")), want: needs},
			{event: ev("PostToolUse", "sub", ran("a")), want: needs}, // same command, but not the one asked about
			{event: ev("PostToolBatch", "sub", batch), want: needs},
			{event: ev("PostToolUse", "", ran("a")), want: working},
		}},
		{"two prompts, answered one at a time", []step{
			{event: ev("PermissionRequest", "", ask("a")), want: needs},
			{event: ev("PermissionRequest", "", ask("b")), want: needs},
			{event: ev("PostToolUse", "", ran("b")), want: needs},
			{event: ev("PostToolUse", "", ran("a")), want: working},
		}},
		{"two identical prompts", []step{
			{event: ev("PermissionRequest", "", ask("a")), want: needs},
			{event: ev("PermissionRequest", "", ask("a")), want: needs},
			{event: ev("PostToolUse", "", ran("a")), want: needs},
			{event: ev("PostToolUse", "", ran("a")), want: working},
		}},
		{"two subagents ask, one is denied", []step{
			{event: ev("Stop", "", background("subagent", "subagent")), want: working},
			{event: ev("PermissionRequest", "s1", ask("a")), want: needs},
			{event: ev("PermissionRequest", "s2", ask("b")), want: needs},
			{event: ev("Notification", "", notification("permission_prompt")), want: needs},
			{event: ev("PostToolBatch", "s1", batch), want: needs},
			{event: ev("UserPromptSubmit", "", ""), want: needs}, // s1 reports back
			{event: ev("Stop", "", background("subagent")), want: needs},
			{event: ev("PostToolUse", "s2", ran("b")), want: working},
			{event: ev("PostToolBatch", "s2", batch), want: working},
			{event: ev("UserPromptSubmit", "", ""), want: working},
			{event: ev("Stop", "", background()), want: done},
		}},
		{"Claude stops while a subagent's prompt waits", []step{
			{event: ev("PermissionRequest", "sub", ask("a")), want: needs},
			{event: ev("Stop", "", background("subagent")), want: needs},
			{event: ev("PostToolUse", "sub", ran("a")), want: working},
		}},
		{"a stopped subagent's prompt goes with it", []step{
			{event: ev("PermissionRequest", "sub", ask("a")), want: needs},
			{event: ev("Stop", "", background("shell")), want: done},
		}},
		{"a background subagent works, then reports back", []step{
			{event: ev("Stop", "", background("subagent", "shell")), want: working},
			{event: ev("UserPromptSubmit", "", ""), want: working},
			{event: ev("Stop", "", background("shell")), want: done},
		}},
		{"a workflow counts as work", []step{{event: ev("Stop", "", background("workflow")), want: working}}},
		{"a shell, monitor or teammate doesn't", []step{
			{event: ev("Stop", "", background("shell", "monitor", "teammate")), want: done},
		}},
		{"a teammate's prompt still counts", []step{
			{event: ev("PermissionRequest", "mate", ask("a")), want: needs},
			{event: ev("Stop", "", background("teammate")), want: needs},
		}},
		{"no list of background tasks", []step{{event: ev("Stop", "", ""), want: done}}},
		{"a list Blip doesn't know", []step{
			{event: ev("Stop", "", `,"background_tasks":"none"`), want: done},
			{event: ev("Stop", "", `,"background_tasks":null`), want: done},
			{event: ev("Stop", "", `,"background_tasks":[{"type":"subagent"},{"type":7}]`), want: done},
		}},
		{"a denied or failed tool", []step{
			{event: ev("PermissionRequest", "", ask("a")), want: needs},
			{event: ev("PostToolBatch", "", batch), want: working},
		}},
		{"a question", []step{
			{event: ev("PreToolUse", "", tool("AskUserQuestion", "q")), want: needs},
			{event: ev("PermissionRequest", "", tool("AskUserQuestion", "q")), want: needs},
			{event: ev("PostToolUse", "", ran("other")), want: needs},
			{event: ev("PostToolUse", "", tool("AskUserQuestion", "q with the answer")+`,"tool_response":{}`), want: working},
		}},
		{"a plan", []step{
			{event: ev("PreToolUse", "", tool("ExitPlanMode", "p")), want: needs},
			{event: ev("PostToolUse", "", tool("ExitPlanMode", "p edited")+`,"tool_response":{}`), want: working},
		}},
		{"a prompt with only a notification", []step{
			{event: ev("Notification", "", notification("permission_prompt")), want: needs},
			{event: ev("PostToolUse", "", ran("a")), want: working},
		}},
		{"an MCP server's question while a prompt waits", []step{
			{event: ev("PermissionRequest", "sub", ask("a")), want: needs},
			{event: ev("Notification", "", notification("elicitation_dialog")), want: needs},
			{event: ev("PostToolUse", "sub", ran("a")), want: working},
		}},
		{"compacting while working", []step{
			{event: ev("UserPromptSubmit", "", ""), want: working},
			{event: ev("SessionStart", "", compact), want: working},
		}},
		{"compacting while a prompt waits", []step{
			{event: ev("PermissionRequest", "sub", ask("a")), want: needs},
			{event: ev("SessionStart", "", compact), want: needs},
			{event: ev("PostToolUse", "", ran("other")), want: needs},
		}},
		{"clear starts afresh", []step{
			{event: ev("PermissionRequest", "sub", ask("a")), want: needs},
			{event: ev("SessionStart", "", `,"source":"clear"`), want: ready},
			{event: ev("PostToolUse", "", ran("other")), want: working},
		}},
		{"Esc at a prompt while a subagent works", []step{
			{event: ev("PermissionRequest", "", ask("a")), want: needs},
			{event: ev("Interrupt", "", `,"source":"user"`), want: stopped},
			{event: ev("PostToolUse", "sub", ran("b")), want: working},
		}},
		{"compacting after Esc", []step{
			{event: ev("UserPromptSubmit", "", ""), want: working},
			{event: ev("Interrupt", "", `,"source":"user"`), want: stopped},
			{event: ev("SessionStart", "", compact), want: stopped},
			{event: ev("UserPromptSubmit", "", ""), want: working},
		}},
		{"an API error, then a new prompt", []step{
			{event: ev("UserPromptSubmit", "", ""), want: working},
			{event: ev("StopFailure", "", apiError), want: failed},
			{event: ev("UserPromptSubmit", "", ""), want: working},
		}},
		{"an API error after an approved tool", []step{
			{event: ev("PermissionRequest", "", ask("a")), want: needs},
			{event: ev("PostToolUse", "", ran("a")), want: working},
			{event: ev("StopFailure", "", apiError), want: failed},
		}},
		{"an API error leaves a subagent's prompt", []step{
			{event: ev("PermissionRequest", "", ask("a")), want: needs},
			{event: ev("PermissionRequest", "sub", ask("b")), want: needs},
			{event: ev("StopFailure", "", apiError), want: needs},
			{event: ev("PostToolUse", "sub", ran("b")), want: working},
		}},
		{"a subagent's API error isn't the main conversation's", []step{
			{event: ev("UserPromptSubmit", "", ""), want: working},
			{event: ev("StopFailure", "sub", apiError), want: working},
		}},
		{"an approved tool fails while another still runs", []step{
			{event: ev("PermissionRequest", "", ask("a")), want: needs},
			{event: ev("PostToolUseFailure", "", failedRun("a")), want: working},
			{event: ev("PostToolUse", "", ran("other")), want: working},
			{event: ev("PostToolBatch", "", batch), want: working},
		}},
		{"a tool fails while another's prompt waits", []step{
			{event: ev("PermissionRequest", "", ask("a")), want: needs},
			{event: ev("PostToolUseFailure", "", failedRun("other")), want: needs},
		}},
		{"late: Esc, after the next prompt", []step{
			{event: ev("UserPromptSubmit", "", ""), want: working, at: 2},
			{event: ev("Interrupt", "", `,"source":"user"`), want: working, at: 1},
		}},
		{"Esc leaves a subagent's prompt", []step{
			{event: ev("PermissionRequest", "", ask("a")), want: needs},
			{event: ev("PermissionRequest", "sub", ask("b")), want: needs},
			{event: ev("Interrupt", "", `,"source":"user"`), want: needs},
			{event: ev("PostToolUse", "sub", ran("b")), want: working},
		}},

		// Hooks run at the same time, so an event can arrive after a newer one.
		{"late: a prompt", []step{
			{event: ev("PostToolUse", "", ran("other")), want: working, at: 2},
			{event: ev("PermissionRequest", "", ask("a")), want: needs, at: 1},
			{event: ev("PostToolUse", "", ran("a")), want: working, at: 3},
		}},
		{"late: a subagent's prompt, after Claude stops", []step{
			{event: ev("Stop", "", background("subagent")), want: working, at: 2},
			{event: ev("PermissionRequest", "sub", ask("a")), want: needs, at: 1},
		}},
		{"late: a prompt that's already over", []step{
			{event: ev("PostToolBatch", "", batch), want: working, at: 2},
			{event: ev("PermissionRequest", "", ask("a")), want: working, at: 1},
		}},
		{"late: a prompt from before Claude finished", []step{
			{event: ev("Stop", "", background()), want: done, at: 2},
			{event: ev("PermissionRequest", "sub", ask("a")), want: done, at: 1},
		}},
		{"late: a finished tool", []step{
			{event: ev("PermissionRequest", "", ask("a")), want: needs, at: 1},
			{event: ev("Notification", "", notification("permission_prompt")), want: needs, at: 3},
			{event: ev("PostToolUse", "", ran("a")), want: working, at: 2},
		}},
		{"late: a finished tool doesn't close a newer prompt", []step{
			{event: ev("PermissionRequest", "", ask("a")), want: needs, at: 2},
			{event: ev("PostToolUse", "", ran("a")), want: needs, at: 1},
			{event: ev("PostToolBatch", "", batch), want: needs, at: 1.5},
		}},
		{"late: a question's first event", []step{
			{event: ev("PermissionRequest", "", tool("AskUserQuestion", "q")), want: needs, at: 2},
			{event: ev("PreToolUse", "", tool("AskUserQuestion", "q")), want: needs, at: 1},
			{event: ev("PostToolUse", "", tool("AskUserQuestion", "q2")+`,"tool_response":{}`), want: working, at: 3},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, _ := testDeps(t)
			for i, s := range tt.steps {
				if s.at == 0 {
					s.at = float64(i + 1)
				}
				at := testNow.Add(-time.Minute + time.Duration(s.at*float64(time.Second)))
				if err := Handle(strings.NewReader(s.event), startedAt(d, at)); err != nil {
					t.Fatal(err)
				}
				if got := readState(t, d); got != s.want {
					t.Fatalf("event %d: state %q, want %q, after %s", i+1, got, s.want, s.event)
				}
			}
		})
	}
}

// The real events of a subagent's prompt match each other.
func TestCapturedSubagentPrompt(t *testing.T) {
	for _, last := range []string{"post-tool-use-subagent.json", "post-tool-batch-subagent.json"} {
		d, _ := testDeps(t)
		for _, s := range []struct {
			file string
			want session.State
		}{
			{"permission-request-subagent.json", session.Needs},
			{"post-tool-use.json", session.Needs},
			{"session-start-compact.json", session.Needs},
			{"stop-subagent-running.json", session.Needs},
			{last, session.Working},
			{"stop-shell-running.json", session.Done},
		} {
			if err := Handle(fixture(t, s.file), d); err != nil {
				t.Fatal(err)
			}
			if got := readState(t, d); got != s.want {
				t.Errorf("after %s: %q, want %q", s.file, got, s.want)
			}
		}
	}
}

// Prompts that open at the same moment are all kept, whatever order their
// hooks finish in.
func TestPromptsAtOnce(t *testing.T) {
	const bursts, agents = 20, 8
	for range bursts {
		d, _ := testDeps(t)
		d.EnsureTray = func() error { return nil }
		at := func(i int) Deps { return startedAt(d, testNow.Add(-time.Hour+time.Duration(i)*time.Millisecond)) }
		if err := Handle(strings.NewReader(ev("UserPromptSubmit", "", "")), at(0)); err != nil {
			t.Fatal(err)
		}
		send := func(from int, event func(agent string) string) {
			var wg sync.WaitGroup
			for i := range agents {
				wg.Go(func() {
					if err := Handle(strings.NewReader(event(fmt.Sprint("s", i))), at(from+i)); err != nil {
						t.Error(err)
					}
				})
			}
			wg.Wait()
		}
		send(1, func(a string) string { return ev("PermissionRequest", a, ask("a")) })
		if s, err := session.Read(d.Dir, testID); err != nil || len(s.Waiting) != agents || s.State != session.Needs {
			t.Fatalf("%d prompts, state %q (%v), want %d", len(s.Waiting), s.State, err, agents)
		}
		send(100, func(a string) string { return ev("PostToolUse", a, ran("a")) })
		if s, err := session.Read(d.Dir, testID); err != nil || len(s.Waiting) != 0 || s.State != session.Working {
			t.Fatalf("%d prompts left, state %q (%v)", len(s.Waiting), s.State, err)
		}
	}
}

// PostToolBatch holds every tool's output, so it isn't parsed, only read.
func TestHugeToolBatch(t *testing.T) {
	d, _ := testDeps(t)
	in := strings.NewReader(ev("PostToolBatch", "", `,"tool_calls":[{"tool_response":"`+strings.Repeat("a", 17<<20)+`"}]`))
	if _, rest, err := readEvent(in); err != nil || !rest {
		t.Fatalf("rest %v, err %v: read all of it", rest, err)
	}
	if _, err := in.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if err := Handle(in, d); err != nil {
		t.Fatal(err)
	}
	if got := readState(t, d); got != session.Working || in.Len() != 0 {
		t.Errorf("state %q, %d bytes unread", got, in.Len())
	}
}

// After the clock is set back, saved prompts are in the future. They mustn't
// keep the dot red.
func TestPromptInFuture(t *testing.T) {
	d, _ := testDeps(t)
	future := testNow.Add(time.Hour)
	s := session.Status{SessionID: testID, State: session.Needs, Updated: future,
		Waiting: []session.Prompt{{Tool: "Bash", At: future}}, Closed: map[string]time.Time{"": future}}
	if err := session.Write(d.Dir, s); err != nil {
		t.Fatal(err)
	}
	if err := Handle(strings.NewReader(ev("PostToolUse", "", ran("a"))), d); err != nil {
		t.Fatal(err)
	}
	if got := readState(t, d); got != session.Working {
		t.Errorf("state %q, want working", got)
	}
}

// What a tool was asked to do may be private, so it's never saved.
func TestInputNotSaved(t *testing.T) {
	d, _ := testDeps(t)
	if err := Handle(strings.NewReader(ev("PermissionRequest", "", ask("hunter2"))), d); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(d.Dir, testID+".json"))
	if err != nil || strings.Contains(string(data), "hunter2") {
		t.Errorf("status file %s (%v)", data, err)
	}
}
