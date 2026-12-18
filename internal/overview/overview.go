// Package overview turns every session's status file into what the tray shows:
// which tray icon shows which sessions, each icon's state, and hover text with
// a line per session.
package overview

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/RyanDBurke/blip/internal/art"
	"github.com/RyanDBurke/blip/internal/session"
	"github.com/RyanDBurke/blip/internal/transcript"
)

// maxTip is the longest hover text Windows shows (128 UTF-16 units with the
// terminating zero).
const maxTip = 127

// Entry is one session as the tray shows it.
type Entry struct {
	ID        string // session ID
	Title     string
	State     session.State
	Updated   time.Time
	Started   time.Time // when the session's claude.exe started; zero if unknown
	ClaudePID uint32    // the session's claude.exe, or 0 if unknown
}

// Line is how a session reads in the hover text and menus, e.g.
// "[blip]: NEEDS YOUR INPUT".
func (e Entry) Line() string {
	return e.Title + ": " + label(e.State)
}

// rank orders states by urgency: higher needs the user's attention sooner.
func rank(s session.State) int {
	switch s {
	case session.Needs:
		return 3
	case session.Working:
		return 2
	case session.Done, session.Stopped:
		return 1
	}
	return 0 // ready, or unknown
}

// iconFor maps a session state to the dot it shows.
func iconFor(s session.State) art.State {
	switch s {
	case session.Needs:
		return art.Needs
	case session.Working:
		return art.Working
	case session.Done:
		return art.Done
	case session.Stopped:
		return art.Stopped
	}
	// A session that hasn't been given a prompt yet has nothing to report.
	return art.Sleeping
}

// label is how a state reads in the hover text. The dot's three colors read
// in capitals: red, yellow, green.
func label(s session.State) string {
	switch s {
	case session.Needs:
		return "NEEDS YOUR INPUT"
	case session.Working:
		return "THINKING..."
	case session.Done:
		return "DONE"
	case session.Stopped:
		return "stopped"
	}
	return "ready"
}

// Sort puts the most urgent sessions first; among equals, the most recently
// updated first.
func Sort(entries []Entry) {
	slices.SortStableFunc(entries, func(a, b Entry) int {
		if c := cmp.Compare(rank(b.State), rank(a.State)); c != 0 {
			return c
		}
		return b.Updated.Compare(a.Updated)
	})
}

// Overall is the state an icon shows for its sessions together: the most
// urgent one wins. No sessions means Blip is asleep.
func Overall(entries []Entry) art.State {
	best := art.Sleeping
	top := -1
	for _, e := range entries {
		if r := rank(e.State); r > top {
			top, best = r, iconFor(e.State)
		}
	}
	return best
}

// Tip is the hover text: one line per session, most urgent first, cut to
// what Windows can show with "+N more" for the rest. Entries must be sorted.
func Tip(entries []Entry) string {
	if len(entries) == 0 {
		return "Blip is sleeping"
	}
	lines := make([]string, len(entries))
	for i, e := range entries {
		lines[i] = e.Line()
	}
	for n := len(lines); n > 0; n-- {
		tip := strings.Join(lines[:n], "\n")
		if n < len(lines) {
			tip += fmt.Sprintf("\n+%d more", len(lines)-n)
		}
		if utf16Len(tip) <= maxTip {
			return tip
		}
	}
	// Even one line is too long: shorten its title, keeping the state.
	more := ""
	if len(lines) > 1 {
		more = fmt.Sprintf("\n+%d more", len(lines)-1)
	}
	state := ": " + label(entries[0].State)
	return cut(entries[0].Title, maxTip-utf16Len(state)-utf16Len(more)) + state + more
}

// utf16Len is a string's length as Windows counts it.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r > 0xFFFF {
			n++
		}
	}
	return n
}

// cut shortens s to at most max UTF-16 units, ending in "…".
func cut(s string, max int) string {
	if utf16Len(s) <= max {
		return s
	}
	out := []rune{}
	n := 1 // room for "…"
	for _, r := range s {
		w := 1
		if r > 0xFFFF {
			w = 2
		}
		if n+w > max {
			break
		}
		out = append(out, r)
		n += w
	}
	return string(out) + "…"
}

// Reader builds entries from the status files, remembering what it read from
// history files between reads.
type Reader struct {
	Dir        string
	titles     transcript.Titles
	interrupts transcript.Interrupts

	mu      sync.Mutex // guards stopped, and Watch creating Dir
	stopped bool
}

// Entries reads every session, sorted most urgent first.
func (r *Reader) Entries() []Entry {
	statuses := session.ReadAll(r.Dir)
	entries := make([]Entry, 0, len(statuses))
	for _, s := range statuses {
		entries = append(entries, Entry{ID: s.SessionID, Title: r.title(s), State: r.state(s),
			Updated: s.Updated, Started: s.ClaudeStarted, ClaudePID: s.ClaudePID})
	}
	Sort(entries)
	return entries
}

// state is the session's state, with one correction the hook can't make:
// a session that's working or waiting on the user, whose history file ends in
// an interrupt newer than the last hook event, was stopped with Esc.
func (r *Reader) state(s session.Status) session.State {
	if s.State != session.Working && s.State != session.Needs {
		return s.State
	}
	if r.interrupts.Since(s.TranscriptPath, s.Updated) {
		return session.Stopped
	}
	return s.State
}

// Current is the tray's icon and hover text right now.
func (r *Reader) Current() (art.State, string) {
	entries := r.Entries()
	return Overall(entries), Tip(entries)
}

// title is the session's name: its /rename or generated title, else the
// folder it runs in.
func (r *Reader) title(s session.Status) string {
	if t := r.titles.Title(s.TranscriptPath); t != "" {
		return t
	}
	if s.Cwd != "" {
		return filepath.Base(s.Cwd)
	}
	return "session " + s.SessionID[:min(8, len(s.SessionID))]
}

// Finished reports whether a session has nothing left to do until the user
// sends another prompt.
func Finished(s session.State) bool {
	return s == session.Done || s == session.Stopped
}

// ClearFinished removes the sessions that are done or stopped, so they drop
// out of Blip. A cleared session comes back with its next hook event, e.g.
// when the user sends it another prompt.
func (r *Reader) ClearFinished() {
	for _, e := range r.Entries() {
		if Finished(e.State) {
			session.Remove(r.Dir, e.ID)
		}
	}
}
