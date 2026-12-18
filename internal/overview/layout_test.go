package overview

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/RyanDBurke/blip/internal/session"
)

func TestLayout(t *testing.T) {
	// s makes a session named id whose claude.exe started `age` minutes after
	// t0, so a lower age is older.
	s := func(id string, age int, st session.State) Entry {
		return Entry{ID: id, Title: id, State: st, Started: t0.Add(time.Duration(age) * time.Minute)}
	}
	a := s("a", 1, session.Done)
	b := s("b", 2, session.Working)
	c := s("c", 3, session.Needs)
	d := s("d", 4, session.Done)
	e := s("e", 5, session.Working)
	f := s("f", 6, session.Needs)
	g := s("g", 7, session.Done)
	unknown := Entry{ID: "u", Title: "u", State: session.Ready} // no claude.exe found
	twin := Entry{ID: "b2", Title: "b2", State: session.Done, Started: b.Started}

	tests := []struct {
		name    string
		entries []Entry // sorted most urgent first, as Layout expects
		n       int
		want    []string // per icon: "-" hidden, "" shown asleep, else its sessions' IDs
	}{
		{"nothing open: icon 1 asleep", nil, 3, []string{"", "-", "-"}},
		{"one session", []Entry{b}, 3, []string{"b", "-", "-"}},
		{"oldest on icon 1, newest on the last", []Entry{c, b, a}, 3, []string{"a", "b", "c"}},
		{"an older session closed: the newer ones move along", []Entry{c, b}, 3, []string{"b", "c", "-"}},
		{"a new session goes after the others", []Entry{c, d, b}, 3, []string{"b", "c", "d"}},
		{"too many: the last icon shows the newest, most urgent first", []Entry{c, e, b, a, d}, 3,
			[]string{"a", "b", "c,e,d"}},
		{"one more than icons", []Entry{c, b, a, d}, 3, []string{"a", "b", "c,d"}},
		// The tray's limit (TODO_0076).
		{"five icons, five sessions: one each", []Entry{c, e, b, a, d}, 5, []string{"a", "b", "c", "d", "e"}},
		{"five icons, three sessions", []Entry{c, b, a}, 5, []string{"a", "b", "c", "-", "-"}},
		{"five icons, seven sessions: the last shows the newest three", []Entry{c, f, e, b, a, d, g}, 5,
			[]string{"a", "b", "c", "d", "f,e,g"}},
		{"one icon shows everything", []Entry{c, b, a}, 1, []string{"c,b,a"}},
		{"one icon, one session", []Entry{b}, 1, []string{"b"}},
		{"unknown start time counts as oldest", []Entry{b, unknown}, 3, []string{"u", "b", "-"}},
		{"same start time: by ID", []Entry{b, twin}, 3, []string{"b", "b2", "-"}},
		{"n below 1 means 1", []Entry{a}, 0, []string{"a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, ic := range Layout(tt.entries, tt.n) {
				if !ic.Shown {
					got = append(got, "-")
					continue
				}
				var ids []string
				for _, e := range ic.Entries {
					ids = append(ids, e.ID)
				}
				got = append(got, strings.Join(ids, ","))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("icons %q, want %q", got, tt.want)
			}
		})
	}
}
