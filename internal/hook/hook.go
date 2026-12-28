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
	FindClaude func() (pid uint32, started time.Time) // the claude.exe running this hook, or in WSL the wsl.exe; 0 if not found
	EnsureTray func() error                           // start blip-tray if it isn't running
	Entrypoint string                                 // what started Claude Code, e.g. "cli" or "claude-vscode"
	InWSL      bool                                   // Claude Code is running in WSL
	Distro     string                                 // the WSL distro's name; "" if unknown
	AppSession string                                 // the Claude desktop app's ID for the session; "" if it isn't the app's
}

// DefaultDeps are the real ones, given the arguments after `blip hook`. It
// fails if Blip's folder can't be found.
func DefaultDeps(args []string) (Deps, error) {
	dir, err := session.Dir()
	if err != nil {
		return Deps{}, err
	}
	d := Deps{
		Dir:        dir,
		Now:        time.Now,
		Started:    processStarted,
		FindClaude: FindClaude,
		EnsureTray: EnsureTray,
		Entrypoint: os.Getenv("CLAUDE_CODE_ENTRYPOINT"),
	}
	d.AppSession = appSession(d.Entrypoint, os.Getenv("CLAUDE_CODE_HOST_SESSION_ID"))
	if d.InWSL, d.Distro = parseArgs(args); d.InWSL {
		d.FindClaude = FindWSL
	}
	return d, nil
}

// appSession is the desktop app's ID for the session, given what started Claude
// Code and the ID in its environment. A claude started inside one of the app's
// sessions may inherit the ID, but isn't that session.
func appSession(entrypoint, id string) string {
	if entrypoint != desktopEntrypoint || !session.ValidAppSession(id) {
		return ""
	}
	return id
}

// parseArgs reads the arguments after `blip hook`: the hooks in a WSL distro
// have "--wsl <distro>". Anything else is ignored, and so is a name that can't
// be a distro's: a hook must never fail.
func parseArgs(args []string) (inWSL bool, distro string) {
	i := slices.Index(args, "--wsl")
	if i < 0 {
		return false, ""
	}
	if i+1 < len(args) && session.ValidDistro(args[i+1]) {
		distro = args[i+1]
	}
	return true, distro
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
// has, only the open prompts and the claude.exe can change. It reports whether it
// wrote the file.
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
	if prev.ClaudeAt.After(d.Now()) {
		prev.ClaudeAt = time.Time{} // likewise, or the dot would keep its window
	}

	// Resuming gives a session a new claude.exe, and the old one may still be
	// running, so the dot goes with the one the user last used. Looking it up
	// is slow, so other events reuse what the status file says.
	tied := false
	unknown := prevErr != nil || prev.ClaudePID == 0
	if action != Delete && (unknown || usesWindow(e) && started.After(prev.ClaudeAt)) {
		tied = tie(&prev, started, d)
		prev.AppSession = d.AppSession // even if not tied: in WSL, the app's sessions never are
	}

	if sameTurn(prev, e) {
		if e.HookEventName == "UserPromptSubmit" { // the turn is already over
			if !tied {
				return false, nil
			}
			err := session.Write(d.Dir, prev)
			return err == nil, err
		}
		if late {
			late, started = false, prev.Updated // only its own prompt is newer
		}
	}
	if action == Delete {
		if late {
			return false, nil
		}
		if !unknown && fromOtherClaude(prev, d) {
			return false, nil // the session is still open in another window
		}
		return false, session.Remove(d.Dir, e.SessionID)
	}
	if late {
		return updateLate(prev, e, started, tied, d)
	}
	track(&prev, e, started)
	if len(prev.Waiting) > 0 && state != session.Needs {
		state, detail = session.Needs, prev.Detail
	}

	err = session.Write(d.Dir, session.Status{
		SessionID:      e.SessionID,
		State:          state,
		Event:          e.HookEventName,
		PromptID:       e.PromptID,
		Detail:         truncate(detail, 200),
		Cwd:            e.Cwd,
		TranscriptPath: e.TranscriptPath,
		ClaudePID:      prev.ClaudePID,
		ClaudeStarted:  prev.ClaudeStarted,
		ClaudeAt:       prev.ClaudeAt,
		WSL:            d.Distro,
		AppSession:     prev.AppSession,
		Updated:        started.UTC(),
		Waiting:        prev.Waiting,
		Closed:         prev.Closed,
		TrayFailed:     prev.TrayFailed,
	})
	return err == nil, err
}

// usesWindow reports whether e means the user is using the session in the
// window it came from: they started or resumed it there, or sent a prompt.
// (UserPromptSubmit is also sent when a background subagent reports back,
// which can't be told apart.)
func usesWindow(e Event) bool {
	return e.HookEventName == "SessionStart" || e.HookEventName == "UserPromptSubmit"
}

// tie makes the claude.exe running this hook the session's, for an event whose
// hook started at the given time. If it can't be found, s keeps the one it has,
// and tie reports false.
func tie(s *session.Status, at time.Time, d Deps) bool {
	pid, started := d.FindClaude()
	if pid == 0 {
		return false
	}
	s.ClaudePID, s.ClaudeStarted, s.ClaudeAt = pid, started.UTC(), at.UTC()
	return true
}

// fromOtherClaude reports whether this hook is run by a claude.exe other than
// the session's. If it can't tell, it says no. Windows reuses process IDs, so
// the start time counts too.
//
// In WSL, closing a window ends its wsl.exe before SessionEnd is sent, so none
// is found. If the session's own is still running, it was another window. (If
// it's only just closing, session.Prune removes the session a moment later.)
func fromOtherClaude(s session.Status, d Deps) bool {
	pid, started := d.FindClaude()
	if pid == 0 {
		return d.InWSL && session.Running(s)
	}
	return pid != s.ClaudePID ||
		!started.IsZero() && !s.ClaudeStarted.IsZero() && !started.Equal(s.ClaudeStarted)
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
// closed. tied means s has a new claude.exe, which must be saved either way.
func updateLate(s session.Status, e Event, at time.Time, tied bool, d Deps) (wrote bool, err error) {
	waiting, closed := slices.Clone(s.Waiting), maps.Clone(s.Closed)
	track(&s, e, at)
	if !tied && slices.Equal(waiting, s.Waiting) && maps.Equal(closed, s.Closed) {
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
