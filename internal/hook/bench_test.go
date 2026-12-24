package hook

import (
	"bytes"
	"testing"
	"time"

	"github.com/RyanDBurke/blip/internal/session"
)

// Benchmarks for the hook's steps; it must stay fast because it runs on
// every Claude Code tool call. Run: go test -bench . ./internal/hook

func BenchmarkFindClaude(b *testing.B) {
	for b.Loop() {
		FindClaude()
	}
}

func BenchmarkTrayRunning(b *testing.B) {
	for b.Loop() {
		trayRunning()
	}
}

func BenchmarkWriteStatus(b *testing.B) {
	dir := b.TempDir()
	s := session.Status{SessionID: testID, State: session.Working, Updated: time.Now()}
	for b.Loop() {
		if err := session.Write(dir, s); err != nil {
			b.Fatal(err)
		}
	}
}

// The steps of a typical event once the session exists: read the old file,
// write the new one, check the tray.
func BenchmarkHandleExistingSession(b *testing.B) {
	d := Deps{
		Dir:        b.TempDir(),
		Now:        time.Now,
		Started:    time.Now,
		FindClaude: func() (uint32, time.Time) { return 4242, time.Now() },
		EnsureTray: func() error { return nil },
	}
	// Issue #58: setup errors are ignored in this file
	session.Write(d.Dir, session.Status{SessionID: testID, ClaudePID: 4242, Updated: time.Now()})
	in := []byte(`{"session_id":"` + testID + `","hook_event_name":"PostToolUse","tool_name":"Bash"}`)
	for b.Loop() {
		if err := Handle(bytes.NewReader(in), d); err != nil {
			b.Fatal(err)
		}
	}
}
