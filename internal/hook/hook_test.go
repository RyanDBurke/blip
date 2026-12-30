package hook

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/RyanDBurke/blip/internal/session"
)

const testID = "0f91fc99-9661-47ac-ab7d-4a02b716a303"

var (
	testNow     = time.Date(2026, 12, 16, 18, 40, 5, 0, time.UTC)
	testHook    = testNow.Add(-30 * time.Millisecond) // when the hook started
	testStarted = time.Date(2026, 12, 16, 18, 2, 11, 0, time.UTC)
)

// testDeps uses a temp folder, a fixed clock and a fake claude.exe, and
// counts how often the tray would be started.
func testDeps(t *testing.T) (Deps, *int) {
	trayStarts := 0
	return Deps{
		Dir:        t.TempDir(),
		Now:        func() time.Time { return testNow },
		Started:    func() time.Time { return testHook },
		FindClaude: func() (uint32, time.Time) { return 4242, testStarted },
		EnsureTray: func() error { trayStarts++; return nil },
	}, &trayStarts
}

func fixture(t *testing.T, name string) *os.File {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

// Every sample event gives the right status file, or none.
func TestFixtures(t *testing.T) {
	tests := []struct {
		file   string
		state  session.State // "" = no status file written
		detail string
	}{
		{"session-start.json", session.Ready, ""},
		{"user-prompt-submit.json", session.Working, ""},
		{"pre-tool-use-ask.json", session.Needs, "question"},
		{"pre-tool-use-plan.json", session.Needs, "plan approval"},
		{"pre-tool-use-other.json", "", ""},
		{"permission-request.json", session.Needs, "permission: Bash"},
		{"notification-permission.json", session.Needs, "Claude needs your permission"},
		{"notification-idle.json", "", ""},
		{"post-tool-use.json", session.Working, ""},
		{"stop.json", session.Done, ""},
		{"stop-subagent-running.json", session.Working, ""},
		{"stop-shell-running.json", session.Done, ""},
		{"permission-request-subagent.json", session.Needs, "permission: Bash"},
		{"post-tool-use-subagent.json", session.Working, ""},
		{"post-tool-batch-subagent.json", session.Working, ""},
		{"session-start-compact.json", "", ""},
		{"interrupt.json", session.Stopped, ""},
		{"interrupt-early-esc.json", session.Stopped, ""},
		{"user-prompt-submit-early-esc.json", session.Working, ""},
		{"stop-failure.json", session.Failed, ""},
		{"post-tool-use-failure.json", session.Working, ""},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			d, trayStarts := testDeps(t)
			if err := Handle(fixture(t, tt.file), d); err != nil {
				t.Fatal(err)
			}
			got, err := session.Read(d.Dir, testID)
			if tt.state == "" {
				if err == nil {
					t.Fatalf("wrote a status file (%s), want none", got.State)
				}
				if *trayStarts != 0 {
					t.Errorf("started the tray for an ignored event")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.State != tt.state || got.Detail != tt.detail {
				t.Errorf("state %q detail %q, want %q %q", got.State, got.Detail, tt.state, tt.detail)
			}
			if got.Cwd != `C:\work` || !strings.HasSuffix(got.TranscriptPath, testID+".jsonl") {
				t.Errorf("cwd %q transcript %q", got.Cwd, got.TranscriptPath)
			}
			if got.ClaudePID != 4242 || !got.ClaudeStarted.Equal(testStarted) || !got.Updated.Equal(testHook) {
				t.Errorf("pid %d started %v updated %v", got.ClaudePID, got.ClaudeStarted, got.Updated)
			}
			if *trayStarts != 1 {
				t.Errorf("tray started %d times, want 1", *trayStarts)
			}
		})
	}
}

func TestSessionEndDeletes(t *testing.T) {
	d, _ := testDeps(t)
	if err := Handle(fixture(t, "stop.json"), d); err != nil {
		t.Fatal(err)
	}
	if err := Handle(fixture(t, "session-end.json"), d); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Read(d.Dir, testID); err == nil {
		t.Error("status file still there after SessionEnd")
	}
}

func TestBadInput(t *testing.T) {
	d, _ := testDeps(t)
	for _, in := range []string{
		"",
		"not json",
		`{"hook_event_name":"Stop"}`, // no session id
		`{"session_id":"../../x","hook_event_name":"Stop"}`, // unsafe id
	} {
		if err := Handle(strings.NewReader(in), d); err == nil {
			t.Errorf("input %q: want an error", in)
		}
	}
	if entries, err := os.ReadDir(d.Dir); err != nil || len(entries) != 0 {
		t.Errorf("bad input wrote files: %v, %v", entries, err)
	}
}

func TestNotificationWithoutType(t *testing.T) {
	tests := []struct {
		msg  string
		want Action
	}{
		{"Claude needs your permission", Write},
		{"Claude is waiting for your input", Ignore},
	}
	for _, tt := range tests {
		got, _, _ := Decide(Event{HookEventName: "Notification", Message: tt.msg})
		if got != tt.want {
			t.Errorf("%q: action %v, want %v", tt.msg, got, tt.want)
		}
	}
}

func TestUnknownEventIgnored(t *testing.T) {
	for _, name := range []string{"SubagentStop", "PreCompact", "SomethingNew"} {
		if got, _, _ := Decide(Event{HookEventName: name}); got != Ignore {
			t.Errorf("%s: action %v, want Ignore", name, got)
		}
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("héllo", 10); got != "héllo" {
		t.Errorf("short string changed: %q", got)
	}
	if got := truncate("abcdef", 4); got != "abc…" {
		t.Errorf("truncate = %q", got)
	}
}

// Looking up claude.exe is slow, so only a start and a prompt do it; the other
// events reuse the status file's.
func TestFindClaudeOnlyWhenUsed(t *testing.T) {
	d, _ := testDeps(t)
	lookups := 0
	d.FindClaude = func() (uint32, time.Time) { lookups++; return 4242, testStarted }
	for i, step := range []struct {
		file string
		want int
	}{
		{"session-start.json", 1},
		{"user-prompt-submit.json", 1},
		{"permission-request.json", 0},
		{"post-tool-use.json", 0},
		{"stop.json", 0},
	} {
		lookups = 0
		at := testHook.Add(time.Duration(i-10) * time.Second)
		if err := Handle(fixture(t, step.file), startedAt(d, at)); err != nil {
			t.Fatal(err)
		}
		if lookups != step.want {
			t.Errorf("%s: looked up claude.exe %d times, want %d", step.file, lookups, step.want)
		}
	}
	got := readStatus(t, d)
	if got.ClaudePID != 4242 || !got.ClaudeStarted.Equal(testStarted) {
		t.Errorf("pid %d started %v not carried forward", got.ClaudePID, got.ClaudeStarted)
	}
}

// A blank chat in the VS Code extension or the desktop app, new or cleared, gets
// no status file until its first prompt; every other session gets one at once.
func TestBlankChat(t *testing.T) {
	tests := []struct {
		entrypoint, source string
		want               bool // a status file
	}{
		{"claude-vscode", "startup", false},
		{"claude-vscode", "resume", true},
		{"claude-vscode", "clear", false},
		{"claude-desktop", "startup", false},
		{"claude-desktop", "resume", true},
		{"claude-desktop", "clear", false},
		{"cli", "startup", true}, // includes VS Code's terminal
		{"cli", "clear", true},
		{"", "startup", true},
	}
	for _, tt := range tests {
		t.Run(tt.entrypoint+" "+tt.source, func(t *testing.T) {
			d, trayStarts := testDeps(t)
			d.Entrypoint = tt.entrypoint
			start := `{"session_id":"` + testID + `","hook_event_name":"SessionStart","source":"` + tt.source + `"}`
			if err := Handle(strings.NewReader(start), d); err != nil {
				t.Fatal(err)
			}
			_, err := session.Read(d.Dir, testID)
			if got := err == nil; got != tt.want || (*trayStarts == 1) != tt.want {
				t.Errorf("status file %v, tray started %d times, want %v", got, *trayStarts, tt.want)
			}

			if err := Handle(fixture(t, "user-prompt-submit.json"), d); err != nil {
				t.Fatal(err)
			}
			if got := readState(t, d); got != session.Working {
				t.Errorf("after the first prompt: %q, want working", got)
			}
		})
	}
}
