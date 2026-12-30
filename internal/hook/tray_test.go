package hook

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/RyanDBurke/blip/internal/session"
)

// A tray that can't start is reported once per session, not at every event,
// and the session's status is kept up to date all the same.
func TestTrayCannotStart(t *testing.T) {
	d, _ := testDeps(t)
	errTray := errors.New("no blip-tray.exe")
	d.EnsureTray = func() error { return errTray }
	const otherID = "1f91fc99-9661-47ac-ab7d-4a02b716a303"

	for i, step := range []struct {
		id, event string
		state     session.State
		reported  bool
	}{
		{testID, "SessionStart", session.Ready, true},
		{testID, "UserPromptSubmit", session.Working, false},
		{testID, "PostToolUse", session.Working, false},
		{otherID, "UserPromptSubmit", session.Working, true},
		{otherID, "PostToolUse", session.Working, false},
	} {
		in := strings.ReplaceAll(event(step.event, ""), testID, step.id)
		at := testNow.Add(time.Duration(i-10) * time.Second)
		err := Handle(strings.NewReader(in), startedAt(d, at))
		if errors.Is(err, errTray) != step.reported {
			t.Errorf("event %d (%s): error %v, want reported %v", i, step.event, err, step.reported)
		}
		s, err := session.Read(d.Dir, step.id)
		if err != nil {
			t.Fatal(err)
		}
		if s.State != step.state || !s.Updated.Equal(at) || s.ClaudePID != 4242 {
			t.Errorf("event %d (%s): status %+v", i, step.event, s)
		}
	}
}

// panicReader panics when it's read.
type panicReader struct{}

func (panicReader) Read([]byte) (int, error) { panic("boom") }

// A panic while dropping the rest of the input doesn't end the program: Go
// would exit 2, which can block the user's prompt.
func TestDrainPanics(t *testing.T) {
	local := t.TempDir()
	t.Setenv("LOCALAPPDATA", local) // for the log
	d, _ := testDeps(t)
	start := strings.TrimSuffix(event("PostToolUse", ""), `"tool_use_id":"toolu_03"}`)
	if err := Handle(io.MultiReader(strings.NewReader(start), panicReader{}), d); err != nil {
		t.Fatal(err)
	}
	if got := readState(t, d); got != session.Working {
		t.Errorf("state %q, want %q", got, session.Working)
	}
	log, err := os.ReadFile(filepath.Join(local, "Blip", "blip.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), "panicReader") {
		t.Errorf("log = %q, want the panic's stack", log)
	}
}
