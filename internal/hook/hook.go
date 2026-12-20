package hook

import (
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/RyanDBurke/blip/internal/session"
)

// maxInput caps how much of stdin is read. PostToolUse input includes the
// tool's whole output, which can be large; Blip needs none of it.
const maxInput = 16 << 20

// Deps are the parts of Handle that touch the outside world, so tests can
// swap them out.
type Deps struct {
	Dir        string                                 // status file folder
	Now        func() time.Time                       // the clock
	FindClaude func() (pid uint32, started time.Time) // the claude.exe running this hook; 0 if not found
	EnsureTray func()                                 // start blip-tray if it isn't running
}

// DefaultDeps are the real ones. It fails if Blip's folder can't be found.
func DefaultDeps() (Deps, error) {
	dir, err := session.Dir()
	if err != nil {
		return Deps{}, err
	}
	return Deps{
		Dir:        dir,
		Now:        time.Now,
		FindClaude: FindClaude,
		EnsureTray: EnsureTray,
	}, nil
}

// Issue #60: this comment is out of date

// Handle reads one hook event from r and updates the session's status file.
// Errors are returned for tests and debugging; `blip hook` ignores them.
func Handle(r io.Reader, d Deps) error {
	var e Event
	// Issue #40: cuts the JSON off at 16 MiB, which then fails to parse
	if err := json.NewDecoder(io.LimitReader(r, maxInput)).Decode(&e); err != nil {
		return fmt.Errorf("read hook event: %w", err)
	}
	if !session.ValidID(e.SessionID) {
		return fmt.Errorf("hook event has invalid session id %q", e.SessionID)
	}

	action, state, detail := Decide(e)
	switch action {
	case Delete:
		return session.Remove(d.Dir, e.SessionID)
	case Ignore:
		return nil
	}

	// A session's claude.exe never changes, so look it up only once: reuse
	// what the last status file recorded.
	var pid uint32
	var started time.Time
	// Issue #41: a resumed session has a new claude.exe; look it up on SessionStart
	if prev, err := session.Read(d.Dir, e.SessionID); err == nil && prev.ClaudePID != 0 {
		pid, started = prev.ClaudePID, prev.ClaudeStarted
	} else {
		pid, started = d.FindClaude()
	}

	s := session.Status{
		SessionID:      e.SessionID,
		State:          state,
		Event:          e.HookEventName,
		Detail:         truncate(detail, 200),
		Cwd:            e.Cwd,
		TranscriptPath: e.TranscriptPath,
		ClaudePID:      pid,
		ClaudeStarted:  started.UTC(),
		Updated:        d.Now().UTC(),
	}
	if err := session.Write(d.Dir, s); err != nil {
		return err
	}
	d.EnsureTray()
	return nil
}

// truncate shortens s to at most n runes.
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
