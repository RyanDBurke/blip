package hook

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/RyanDBurke/blip/internal/session"
)

// window is a claude.exe that a session is open in.
type window struct {
	pid     uint32
	started time.Time
}

var (
	windowA = window{4242, testStarted}
	windowB = window{5353, testStarted.Add(10 * time.Minute)}
	reusedA = window{4242, testStarted.Add(10 * time.Minute)} // A's process ID, on another claude.exe
	unknown = window{}                                        // claude.exe can't be found
)

// send handles an event from w. Events with a higher sec have hooks that
// started later. prompt is the event's prompt_id.
func (w window) send(t *testing.T, d Deps, sec int, name, prompt string) {
	t.Helper()
	d = startedAt(d, testNow.Add(time.Duration(sec-100)*time.Second))
	d.FindClaude = func() (uint32, time.Time) { return w.pid, w.started }
	in := `{"prompt_id":"` + prompt + `",` + strings.TrimPrefix(event(name, ""), "{")
	if err := Handle(strings.NewReader(in), d); err != nil {
		t.Fatal(err)
	}
}

// checkTied fails unless the session is tied to w and in the given state.
func checkTied(t *testing.T, d Deps, w window, state session.State) {
	t.Helper()
	s, err := session.Read(d.Dir, testID)
	if err != nil {
		t.Fatalf("the dot is gone: %v", err)
	}
	if s.ClaudePID != w.pid || !s.ClaudeStarted.Equal(w.started) {
		t.Errorf("tied to %d started %v, want %d started %v", s.ClaudePID, s.ClaudeStarted, w.pid, w.started)
	}
	if s.State != state {
		t.Errorf("state %q, want %q", s.State, state)
	}
}

// A session's dot goes with the window it was last started, resumed or sent a
// prompt in, whatever order the hooks finish in.
func TestDotFollowsWindow(t *testing.T) {
	type step struct {
		from         window
		sec          int
		name, prompt string
	}
	resumed := []step{ // in B, while it's still open in A
		{windowA, 1, "SessionStart", ""},
		{windowA, 2, "UserPromptSubmit", "p1"},
		{windowA, 3, "Stop", "p1"},
		{windowB, 10, "SessionStart", ""},
	}
	tests := []struct {
		name  string
		then  []step
		want  window
		state session.State
	}{
		{"resumed", nil, windowB, session.Ready},
		{"prompt in the new window", []step{{windowB, 11, "UserPromptSubmit", "p2"}}, windowB, session.Working},
		{"prompt in the old window", []step{{windowA, 11, "UserPromptSubmit", "p2"}}, windowA, session.Working},
		{"back and forth", []step{
			{windowA, 11, "UserPromptSubmit", "p2"}, {windowB, 12, "UserPromptSubmit", "p3"},
		}, windowB, session.Working},
		{"tool in the old window", []step{{windowA, 11, "PostToolUse", "p1"}}, windowB, session.Working},
		{"stop in the old window", []step{{windowA, 11, "Stop", "p1"}}, windowB, session.Done},
		{"old window closed", []step{
			{windowB, 11, "UserPromptSubmit", "p2"}, {windowA, 12, "SessionEnd", ""},
		}, windowB, session.Working},
		{"process ID reused", []step{{reusedA, 11, "UserPromptSubmit", "p2"}, {windowA, 12, "SessionEnd", ""}},
			reusedA, session.Working},
		{"prompt, claude.exe not found", []step{{unknown, 11, "UserPromptSubmit", "p2"}}, windowB, session.Working},
		{"resume, claude.exe not found", []step{{unknown, 11, "SessionStart", ""}}, windowB, session.Ready},
		{"prompt overtaken by its own turn", []step{
			{windowA, 12, "Stop", "p2"}, {windowA, 11, "UserPromptSubmit", "p2"},
		}, windowA, session.Done},
		{"prompt overtaken by the resume", []step{{windowA, 9, "UserPromptSubmit", "p2"}}, windowB, session.Ready},
		{"instant Esc, prompt's hook last", []step{
			{windowA, 11, "Interrupt", "p2"}, {windowA, 12, "UserPromptSubmit", "p2"},
		}, windowA, session.Stopped},
		{"instant Esc, prompt's hook first but slower", []step{
			{windowA, 12, "Interrupt", "p2"}, {windowA, 11, "UserPromptSubmit", "p2"},
		}, windowA, session.Stopped},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, _ := testDeps(t)
			for _, s := range append(resumed[:len(resumed):len(resumed)], tt.then...) {
				s.from.send(t, d, s.sec, s.name, s.prompt)
			}
			checkTied(t, d, tt.want, tt.state)
		})
	}
}

// Closing the window the dot is tied to removes it, and so does a SessionEnd
// that can't say which window it's from.
func TestTiedWindowCloses(t *testing.T) {
	for name, from := range map[string]window{"tied": windowB, "unknown": unknown} {
		t.Run(name, func(t *testing.T) {
			d, _ := testDeps(t)
			windowA.send(t, d, 1, "SessionStart", "")
			windowB.send(t, d, 2, "SessionStart", "")
			from.send(t, d, 3, "SessionEnd", "")
			if _, err := session.Read(d.Dir, testID); err == nil {
				t.Error("the dot is still there")
			}
		})
	}
}

// If the clock was set back, a tie saved in the future doesn't last until the
// clock catches up.
func TestTieInFuture(t *testing.T) {
	d, _ := testDeps(t)
	windowA.send(t, d, 1, "SessionStart", "")
	s, err := session.Read(d.Dir, testID)
	if err != nil {
		t.Fatal(err)
	}
	s.ClaudeAt = testNow.Add(time.Hour)
	if err := session.Write(d.Dir, s); err != nil {
		t.Fatal(err)
	}
	windowB.send(t, d, 2, "UserPromptSubmit", "p1")
	checkTied(t, d, windowB, session.Working)
}

// The clean-up goes by the window last used: resuming just after the old
// claude.exe exits keeps the dot, and the new one exiting removes it.
func TestPruneAfterResume(t *testing.T) {
	cmd := exec.Command("cmd", "/c", "exit")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	exited := window{uint32(cmd.Process.Pid), testStarted}
	running := window{uint32(os.Getpid()), processStarted()}

	d, _ := testDeps(t)
	exited.send(t, d, 1, "SessionStart", "")
	running.send(t, d, 2, "SessionStart", "")
	session.Prune(d.Dir)
	checkTied(t, d, running, session.Ready)

	exited.send(t, d, 3, "UserPromptSubmit", "p1")
	session.Prune(d.Dir)
	if _, err := session.Read(d.Dir, testID); err == nil {
		t.Error("the dot is still there after its claude.exe exited")
	}
}
