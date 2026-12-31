package overview

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/RyanDBurke/blip/internal/session"
)

const claudeSession = "0f91fc99-9661-47ac-ab7d-4a02b716a303"

// claudeJSON is Claude Code's own file for a session, as it writes them.
func claudeJSON(id, status string, prompted, changed time.Time) string {
	ms := func(t time.Time) string { return strconv.FormatInt(t.UnixMilli(), 10) }
	return `{"pid":4242,"sessionId":"` + id + `","status":"` + status + `","statusUpdatedAt":` + ms(changed) + `,"promptedAt":` + ms(prompted) + `}`
}

// A prompt canceled while another program's hook held it up sends no event,
// but Claude Code's own file for the session says it's idle again.
func TestCanceledPrompt(t *testing.T) {
	prompted := t0.Add(-30 * time.Millisecond) // just before the prompt's hook started, at t0
	after := t0.Add(400 * time.Millisecond)
	idle := claudeJSON(claudeSession, "idle", prompted, after)
	tests := []struct {
		name, file string // file "" = none
		state      session.State
		event      string
		want       session.State
	}{
		{"canceled", idle, session.Working, "UserPromptSubmit", session.Stopped},
		{"canceled before Blip's hook had started", claudeJSON(claudeSession, "idle", prompted, t0.Add(-10*time.Millisecond)),
			session.Working, "UserPromptSubmit", session.Stopped},
		{"canceled with a background shell running", claudeJSON(claudeSession, "shell", prompted, after),
			session.Working, "UserPromptSubmit", session.Stopped},
		{"still going", claudeJSON(claudeSession, "busy", prompted, t0), session.Working, "UserPromptSubmit", session.Working},
		{"idle since before this prompt", claudeJSON(claudeSession, "idle", prompted, t0.Add(-time.Minute)),
			session.Working, "UserPromptSubmit", session.Working},
		{"idle since before a subagent reported back", claudeJSON(claudeSession, "idle", t0.Add(-time.Hour), t0.Add(-time.Minute)),
			session.Working, "UserPromptSubmit", session.Working},
		{"another session in the same claude.exe", claudeJSON("another", "idle", prompted, after),
			session.Working, "UserPromptSubmit", session.Working},
		{"subagents running after a reply", idle, session.Working, "Stop", session.Working},
		{"a tool ran", idle, session.Working, "PostToolUse", session.Working},
		{"a prompt is open", idle, session.Needs, "UserPromptSubmit", session.Needs},
		{"done", idle, session.Done, "Stop", session.Done},
		{"no file", "", session.Working, "UserPromptSubmit", session.Working},
		{"not JSON", "{", session.Working, "UserPromptSubmit", session.Working},
		{"no status in it", `{"pid":4242,"sessionId":"` + claudeSession + `"}`, session.Working, "UserPromptSubmit", session.Working},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config, dir := t.TempDir(), t.TempDir()
			if tt.file != "" {
				writeClaudeFile(t, config, tt.file)
			}
			s := session.Status{SessionID: claudeSession, State: tt.state, Event: tt.event, ClaudePID: 4242, Updated: t0,
				TranscriptPath: filepath.Join(config, "projects", "C--work", claudeSession+".jsonl")}
			if err := session.Write(dir, s); err != nil {
				t.Fatal(err)
			}
			r := Reader{Dir: dir}
			if got := r.Entries(); len(got) != 1 || got[0].State != tt.want {
				t.Errorf("got %+v, want %q", got, tt.want)
			}
		})
	}
}

// A real file, from a prompt canceled during a slow hook.
func TestCanceledPromptCaptured(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "claude-session-idle.json"))
	if err != nil {
		t.Fatal(err)
	}
	config := t.TempDir()
	writeClaudeFile(t, config, string(data))
	s := session.Status{SessionID: claudeSession, State: session.Working, Event: "UserPromptSubmit", ClaudePID: 4242,
		Updated:        time.UnixMilli(1797928386475).Add(22 * time.Millisecond),
		TranscriptPath: filepath.Join(config, "projects", "C--work", claudeSession+".jsonl")}
	if !promptCanceled(s) {
		t.Error("not seen as canceled")
	}
}

// Approving a permission prompt sends no event, but Claude Code's own file for
// the session goes back to busy once every open prompt is answered.
func TestAnsweredPrompt(t *testing.T) {
	prompted := t0.Add(-time.Minute)
	after := t0.Add(3 * time.Second)
	bash := session.Prompt{Tool: "Bash", Input: "1", At: t0}
	subagent := session.Prompt{Agent: "a1", Tool: "Bash", Input: "2", At: t0.Add(2 * time.Second)}
	one, two := []session.Prompt{bash}, []session.Prompt{bash, subagent}
	busy := claudeJSON(claudeSession, "busy", prompted, after)
	tests := []struct {
		name, file string // file "" = none
		state      session.State
		waiting    []session.Prompt
		wsl        string
		want       session.State
	}{
		{"approved", busy, session.Needs, one, "", session.Working},
		{"approved at once by another program's hook", claudeJSON(claudeSession, "busy", prompted, t0.Add(134*time.Millisecond)),
			session.Needs, one, "", session.Working},
		{"both approved", busy, session.Needs, two, "", session.Working},
		{"busy since before the prompt", claudeJSON(claudeSession, "busy", prompted, t0.Add(-time.Second)),
			session.Needs, one, "", session.Needs},
		{"another prompt opened since", claudeJSON(claudeSession, "busy", prompted, t0.Add(time.Second)),
			session.Needs, two, "", session.Needs},
		{"still waiting", claudeJSON(claudeSession, "waiting", prompted, after), session.Needs, one, "", session.Needs},
		{"idle", claudeJSON(claudeSession, "idle", prompted, after), session.Needs, one, "", session.Needs},
		{"idle with a background shell running", claudeJSON(claudeSession, "shell", prompted, after), session.Needs, one, "", session.Needs},
		{"another session in the same claude.exe", claudeJSON("another", "busy", prompted, after), session.Needs, one, "", session.Needs},
		{"no list of prompts", busy, session.Needs, nil, "", session.Needs},
		{"no file", "", session.Needs, one, "", session.Needs},
		{"not JSON", "{", session.Needs, one, "", session.Needs},
		{"no status in it", `{"pid":4242,"sessionId":"` + claudeSession + `"}`, session.Needs, one, "", session.Needs},
		{"in WSL", busy, session.Needs, one, "Ubuntu", session.Needs},
		{"API error", busy, session.Failed, nil, "", session.Failed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config, dir := t.TempDir(), t.TempDir()
			if tt.file != "" {
				writeClaudeFile(t, config, tt.file)
			}
			s := session.Status{SessionID: claudeSession, State: tt.state, Event: "PermissionRequest", ClaudePID: 4242, Updated: t0,
				Waiting: tt.waiting, WSL: tt.wsl, TranscriptPath: filepath.Join(config, "projects", "C--work", claudeSession+".jsonl")}
			if err := session.Write(dir, s); err != nil {
				t.Fatal(err)
			}
			r := Reader{Dir: dir}
			if got := r.Entries(); len(got) != 1 || got[0].State != tt.want {
				t.Errorf("got %+v, want %q", got, tt.want)
			}
		})
	}
}

// A real file, from just after a permission prompt was approved, with the time
// Blip's own hook for that prompt started.
func TestAnsweredPromptCaptured(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "claude-session-approved.json"))
	if err != nil {
		t.Fatal(err)
	}
	config := t.TempDir()
	writeClaudeFile(t, config, string(data))
	opened := time.Date(2026, 12, 31, 0, 10, 55, 72308500, time.UTC)
	s := session.Status{SessionID: claudeSession, State: session.Needs, Event: "PermissionRequest", ClaudePID: 4242, Updated: opened,
		Waiting:        []session.Prompt{{Tool: "Bash", Input: "0e034d25489d213f", At: opened}},
		TranscriptPath: filepath.Join(config, "projects", "C--work", claudeSession+".jsonl")}
	if got := state(s); got != session.Working {
		t.Errorf("got %q, want %q", got, session.Working)
	}
}

// A history path that isn't in Claude Code's folders leads nowhere.
func TestClaudeFilePath(t *testing.T) {
	for path, want := range map[string]string{
		`C:\Users\dev\.claude\projects\C--work\x.jsonl`: `C:\Users\dev\.claude\sessions\4242.json`,
		`C:\work\x.jsonl`: "",
		"":                "",
	} {
		if got := claudeSessionPath(session.Status{TranscriptPath: path, ClaudePID: 4242}); got != want {
			t.Errorf("%q: %q, want %q", path, got, want)
		}
	}
	if got := claudeSessionPath(session.Status{TranscriptPath: `C:\c\projects\p\x.jsonl`}); got != "" {
		t.Errorf("no process ID: %q", got)
	}
	inWSL := session.Status{TranscriptPath: "/home/dev/.claude/projects/p/x.jsonl", ClaudePID: 4242, WSL: "Ubuntu"}
	if got := claudeSessionPath(inWSL); got != "" {
		t.Errorf("in WSL: %q", got)
	}
}

func writeClaudeFile(t *testing.T, config, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(config, "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "sessions", "4242.json"), []byte(strings.TrimSpace(contents)), 0o644); err != nil {
		t.Fatal(err)
	}
}
