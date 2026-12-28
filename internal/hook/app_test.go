package hook

import (
	"testing"

	"github.com/RyanDBurke/blip/internal/session"
)

const testApp = "local_5b9b88e1-c5c7-4e3a-b80b-b7c48e869f6c"

// Only the desktop app's own sessions have its ID, not a claude started inside
// one that inherited the variable.
func TestAppSession(t *testing.T) {
	tests := []struct{ entrypoint, id, want string }{
		{"claude-desktop", testApp, testApp},
		{"claude-desktop", "", ""},
		{"claude-desktop", "local_a&b=c", ""},
		{"cli", testApp, ""},
		{"sdk-cli", testApp, ""},
	}
	for _, tt := range tests {
		if got := appSession(tt.entrypoint, tt.id); got != tt.want {
			t.Errorf("%s %q: got %q, want %q", tt.entrypoint, tt.id, got, tt.want)
		}
	}
}

// The status file keeps the app's ID until the session is used somewhere else,
// and has it in WSL too, where the app's sessions have no wsl.exe of their own.
func TestAppSessionSaved(t *testing.T) {
	for _, where := range []struct {
		name string
		from window
	}{{"Windows", windowA}, {"WSL", unknown}} {
		t.Run(where.name, func(t *testing.T) {
			d, _ := testDeps(t)
			app := d
			app.AppSession = testApp
			check := func(after, want string) {
				t.Helper()
				if s, _ := session.Read(d.Dir, testID); s.AppSession != want {
					t.Errorf("after %s: app session %q, want %q", after, s.AppSession, want)
				}
			}
			for i, event := range []string{"UserPromptSubmit", "PostToolUse", "Stop"} {
				where.from.send(t, app, i+1, event, "p1")
				check(event, testApp)
			}
			windowB.send(t, d, 4, "SessionStart", "")
			check("resuming in a terminal", "")
			where.from.send(t, app, 5, "PostToolUse", "p1")
			check("a tool finishing in the app", "")
			where.from.send(t, app, 6, "UserPromptSubmit", "p2")
			check("a prompt in the app", testApp)
		})
	}
}
