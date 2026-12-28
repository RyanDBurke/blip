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
	"unicode"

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
	ClaudePID uint32    // the session's claude.exe (in WSL, its wsl.exe), or 0 if unknown

	// AppSession is the Claude desktop app's ID for the session, or "" if it
	// isn't in the app.
	AppSession string
}

// What the session list, the hover text and the menu say with nothing open.
const (
	NoSessions = "No sessions open"
	Sleeping   = "SLEEPING"
)

// Closed is the status of a session that closed while a list shows it.
const Closed = "CLOSED"

// Statuses is every status a list can show, so that it can make room for the
// widest.
func Statuses() []string {
	all := []string{Sleeping, Closed}
	for _, s := range []session.State{session.Ready, session.Working, session.Needs, session.Failed, session.Done, session.Stopped} {
		all = append(all, label(s))
	}
	return all
}

// Status is how a session's state reads, e.g. "NEEDS YOUR INPUT".
func (e Entry) Status() string {
	return label(e.State)
}

// line is how a session reads in the plain hover text, e.g.
// "[blip]: NEEDS YOUR INPUT".
func (e Entry) line() string {
	return e.Title + ": " + e.Status()
}

// More is how n sessions that don't fit are summed up.
func More(n int) string {
	return fmt.Sprintf("+%d more", n)
}

// rank orders states by urgency: higher needs the user's attention sooner.
func rank(s session.State) int {
	switch s {
	case session.Needs, session.Failed:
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
	case session.Needs, session.Failed:
		return art.Needs // the same red: both wait for the user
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

// label is how a state reads wherever a session is listed.
func label(s session.State) string {
	switch s {
	case session.Needs:
		return "NEEDS YOUR INPUT"
	case session.Failed:
		return "API ERROR"
	case session.Working:
		return "THINKING..."
	case session.Done:
		return "DONE"
	case session.Stopped:
		return "STOPPED"
	}
	return "READY"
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

// Tip is the plain hover text, which screen readers read (the tray draws its
// own list, internal/tray/listwindow.go): one line per session, most urgent first, cut to
// what Windows can show with "+N more" for the rest. Entries must be sorted.
func Tip(entries []Entry) string {
	if len(entries) == 0 {
		return NoSessions + ": " + Sleeping
	}
	lines := make([]string, len(entries))
	for i, e := range entries {
		lines[i] = e.line()
	}
	for n := len(lines); n > 0; n-- {
		tip := strings.Join(lines[:n], "\n")
		if n < len(lines) {
			tip += "\n" + More(len(lines)-n)
		}
		if utf16Len(tip) <= maxTip {
			return tip
		}
	}
	// Even one line is too long: shorten its title, keeping the state.
	more := ""
	if len(lines) > 1 {
		more = "\n" + More(len(lines)-1)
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

// Reader builds entries from the status files, remembering the titles it read
// from history files between reads.
type Reader struct {
	Dir     string
	Crashed func() // called if reading a title in the background panics, once that's logged

	titles transcript.Titles
	wsl    wslTitles

	mu      sync.Mutex // guards stopped, and Watch creating Dir
	stopped bool
}

// Entries reads every session, sorted most urgent first.
func (r *Reader) Entries() []Entry {
	statuses := session.ReadAll(r.Dir)
	entries := make([]Entry, 0, len(statuses))
	for _, s := range statuses {
		entries = append(entries, Entry{ID: s.SessionID, Title: r.title(s), State: state(s),
			Updated: s.Updated, Started: s.ClaudeStarted, ClaudePID: s.ClaudePID, AppSession: s.AppSession})
	}
	Sort(entries)
	return entries
}

// Issue #60: has unused parts

// Current is the tray's icon and hover text right now.
func (r *Reader) Current() (art.State, string) {
	entries := r.Entries()
	return Overall(entries), Tip(entries)
}

// title is the session's name: its /rename or generated title, else the
// folder it runs in.
func (r *Reader) title(s session.Status) string {
	var known string
	if path := wslPath(s); path != "" {
		known = r.wsl.title(path, s, r.Crashed)
	} else {
		known = r.titles.Title(s.TranscriptPath)
	}
	if t := cleanTitle(known); t != "" {
		return t
	}
	if s.Cwd != "" {
		if t := cleanTitle(filepath.Base(s.Cwd)); t != "" {
			return t
		}
	}
	return "session " + s.SessionID[:min(8, len(s.SessionID))]
}

// cleanTitle makes s a single line without control characters. Titles come
// from outside: a line break would split a session over several lines, and
// Windows takes a zero character as the end of the text.
func cleanTitle(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}
