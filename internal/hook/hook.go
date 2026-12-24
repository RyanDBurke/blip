package hook

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/RyanDBurke/blip/internal/logfile"
	"github.com/RyanDBurke/blip/internal/session"
)

// How long a hook waits for things outside its control. Claude Code gives all
// SessionEnd hooks 1.5 s together, so these stay well under that.
const (
	lockWait  = 500 * time.Millisecond // for another hook of the same session
	drainWait = 500 * time.Millisecond // for the rest of the input
)

// Deps are the parts of Handle that touch the outside world, so tests can
// swap them out.
type Deps struct {
	Dir        string                                 // status file folder
	Now        func() time.Time                       // the clock
	Started    func() time.Time                       // when this blip.exe started, which orders events
	FindClaude func() (pid uint32, started time.Time) // the claude.exe running this hook; 0 if not found
	EnsureTray func() error                           // start blip-tray if it isn't running
	Entrypoint string                                 // what started Claude Code, e.g. "cli" or "claude-vscode"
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
		Started:    processStarted,
		FindClaude: FindClaude,
		EnsureTray: EnsureTray,
		Entrypoint: os.Getenv("CLAUDE_CODE_ENTRYPOINT"),
	}, nil
}

// Handle reads one hook event from r and updates the session's status file.
// `blip hook` logs the error it returns.
func Handle(r io.Reader, d Deps) error {
	e, rest, err := readEvent(r)
	if err != nil {
		return fmt.Errorf("read hook event: %w", err)
	}
	if rest {
		defer drain(r) // last, once the status file is up to date
	}
	if !session.ValidID(e.SessionID) {
		return fmt.Errorf("hook event has invalid session id %q", e.SessionID)
	}
	action, state, detail := Decide(e)
	if action == Ignore || blankChat(e, d.Entrypoint) {
		return nil
	}
	wrote, err := update(e, action, state, detail, d)
	if wrote {
		if trayErr := d.EnsureTray(); trayErr != nil && firstTrayFailure(e.SessionID, d) {
			err = errors.Join(err, trayErr)
		}
	}
	return err
}

// firstTrayFailure reports whether this is the first time the session couldn't
// start the tray, and notes it in the status file, so it's logged once rather
// than at every event. If it can't tell, it says yes: a repeat is better than
// nothing in the log.
func firstTrayFailure(id string, d Deps) bool {
	if unlock, err := session.Lock(id, lockWait); err == nil {
		defer unlock()
	}
	s, err := session.Read(d.Dir, id)
	if err != nil {
		return true
	}
	if s.TrayFailed {
		return false
	}
	s.TrayFailed = true
	session.Write(d.Dir, s) // if this fails, the next event logs it again
	return true
}

// update writes or deletes the session's status file. If a newer event already
// has, only the open prompts can change. It reports whether it wrote the file.
func update(e Event, action Action, state session.State, detail string, d Deps) (wrote bool, err error) {
	// Hooks of one session take turns. If another is stuck, carry on without
	// the lock: they might clash, but giving up would surely lose this event.
	if unlock, err := session.Lock(e.SessionID, lockWait); err == nil {
		defer unlock()
	}

	started := d.Started()
	prev, prevErr := session.Read(d.Dir, e.SessionID)
	late := prevErr == nil && prev.Updated.After(started)
	// Saved times in the future mean the clock was changed: ignore them, or
	// the dot would freeze until the clock caught up.
	if late && prev.Updated.After(d.Now()) {
		late, prev.Waiting, prev.Closed = false, nil, nil
	}
	if sameTurn(prev, e) {
		if e.HookEventName == "UserPromptSubmit" {
			return false, nil // the turn is already over
		}
		if late {
			late, started = false, prev.Updated // only its own prompt is newer
		}
	}
	if action == Delete {
		if late {
			return false, nil
		}
		return false, session.Remove(d.Dir, e.SessionID)
	}
	if late {
		return updateLate(prev, e, started, d)
	}
	track(&prev, e, started)
	if len(prev.Waiting) > 0 && state != session.Needs {
		state, detail = session.Needs, prev.Detail
	}

	// A session's claude.exe never changes, so look it up only once: reuse
	// what the last status file recorded.
	var pid uint32
	var claudeStarted time.Time
	// Issue #88: a resumed session has a new claude.exe; look it up on SessionStart
	if prevErr == nil && prev.ClaudePID != 0 {
		pid, claudeStarted = prev.ClaudePID, prev.ClaudeStarted
	} else {
		pid, claudeStarted = d.FindClaude()
	}

	err = session.Write(d.Dir, session.Status{
		SessionID:      e.SessionID,
		State:          state,
		Event:          e.HookEventName,
		PromptID:       e.PromptID,
		Detail:         truncate(detail, 200),
		Cwd:            e.Cwd,
		TranscriptPath: e.TranscriptPath,
		ClaudePID:      pid,
		ClaudeStarted:  claudeStarted.UTC(),
		Updated:        started.UTC(),
		Waiting:        prev.Waiting,
		Closed:         prev.Closed,
		TrayFailed:     prev.TrayFailed,
	})
	return err == nil, err
}

// sameTurn reports whether e and the last saved event are the start of a turn
// and its early end, in either order. The prompt's hook runs in the background
// (see setup.Hooks), so when a turn ends at once, with Esc or an API error, the
// order their hooks start in doesn't say which came first.
func sameTurn(prev session.Status, e Event) bool {
	if e.PromptID == "" || e.PromptID != prev.PromptID {
		return false
	}
	ends := func(event string) bool { return event == "Interrupt" || event == "StopFailure" }
	return e.HookEventName == "UserPromptSubmit" && ends(prev.Event) ||
		ends(e.HookEventName) && prev.Event == "UserPromptSubmit"
}

// updateLate updates only the open prompts, for an event that a newer one
// overtook. The state changes only if the first prompt opened or the last one
// closed.
func updateLate(s session.Status, e Event, at time.Time, d Deps) (wrote bool, err error) {
	waiting, closed := slices.Clone(s.Waiting), maps.Clone(s.Closed)
	track(&s, e, at)
	if slices.Equal(waiting, s.Waiting) && maps.Equal(closed, s.Closed) {
		return false, nil
	}
	if len(s.Waiting) > 0 {
		s.State = session.Needs
	} else if s.State == session.Needs {
		s.State = session.Working
	}
	err = session.Write(d.Dir, s)
	return err == nil, err
}

// drain reads and drops the rest of r, so Claude Code doesn't get an error
// writing to a program that has exited. It gives up after drainWait.
func drain(r io.Reader) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer logfile.Recover(nil) // a panic here would exit 2, which can block the user's prompt
		io.Copy(io.Discard, r)
	}()
	select {
	case <-done:
	case <-time.After(drainWait):
	}
}

// truncate shortens s to at most n runes.
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
