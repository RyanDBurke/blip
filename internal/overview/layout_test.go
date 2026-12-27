package overview

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/RyanDBurke/blip/internal/art"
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
		// The tray's limit.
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

// Sessions s1, s2, ... open and close around the tray's five icons. Closing one
// moves only the newer ones.
func TestLayoutOpenAndClose(t *testing.T) {
	tests := []struct {
		name string
		open []int
		want string // the icons, from 1 to 5
	}{
		{"four", []int{1, 2, 3, 4}, "s1 s2 s3 s4 -"},
		{"a fifth opens", []int{1, 2, 3, 4, 5}, "s1 s2 s3 s4 s5"},
		{"a sixth opens: the last icon is shared", []int{1, 2, 3, 4, 5, 6}, "s1 s2 s3 s4 s5+s6"},
		{"nine", []int{1, 2, 3, 4, 5, 6, 7, 8, 9}, "s1 s2 s3 s4 s5+s6+s7+s8+s9"},
		{"ten: no session is left out", []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, "s1 s2 s3 s4 s5+s6+s7+s8+s9+s10"},
		{"of six, the oldest closes: each has its own icon again", []int{2, 3, 4, 5, 6}, "s2 s3 s4 s5 s6"},
		{"of six, a middle one closes: the older ones stay", []int{1, 2, 4, 5, 6}, "s1 s2 s4 s5 s6"},
		{"of six, the newest closes: nothing moves", []int{1, 2, 3, 4, 5}, "s1 s2 s3 s4 s5"},
		{"of five, the oldest closes", []int{2, 3, 4, 5}, "s2 s3 s4 s5 -"},
		{"of seven, the oldest closes: s5 leaves the shared icon", []int{2, 3, 4, 5, 6, 7}, "s2 s3 s4 s5 s6+s7"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var entries []Entry
			for _, n := range tt.open {
				entries = append(entries, Entry{ID: fmt.Sprintf("s%d", n), State: session.Done,
					Started: t0.Add(time.Duration(n) * time.Minute)})
			}
			var icons []string
			for _, ic := range Layout(entries, 5) {
				if !ic.Shown {
					icons = append(icons, "-")
					continue
				}
				var ids []string
				for _, e := range ic.Entries {
					ids = append(ids, e.ID)
				}
				icons = append(icons, strings.Join(ids, "+"))
			}
			if got := strings.Join(icons, " "); got != tt.want {
				t.Errorf("icons %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDots(t *testing.T) {
	one := func(s art.State) art.Dots { return art.Dots{Front: s} }
	two := func(front, back art.State) art.Dots { return art.Dots{Front: front, Two: true, Back: back} }
	tests := []struct {
		name   string
		states []session.State // oldest first
		want   art.Dots
	}{
		{"asleep", nil, one(art.Sleeping)},
		{"one session", []session.State{session.Working}, one(art.Working)},
		{"the oldest is in front, though the other needs the user", []session.State{session.Done, session.Needs}, two(art.Done, art.Needs)},
		{"the most urgent of the others is behind", []session.State{session.Done, session.Done, session.Needs, session.Working}, two(art.Done, art.Needs)},
		{"the oldest is the most urgent", []session.State{session.Failed, session.Done, session.Working}, two(art.Needs, art.Working)},
		{"all the same", []session.State{session.Working, session.Working}, two(art.Working, art.Working)},
		{"not given a prompt yet: gray", []session.State{session.Ready, session.Ready}, two(art.Sleeping, art.Sleeping)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var entries []Entry
			for i, s := range tt.states {
				entries = append(entries, Entry{ID: fmt.Sprint(i), State: s, Started: t0.Add(time.Duration(i) * time.Minute)})
			}
			Sort(entries) // as Layout gets them
			before := slices.Clone(entries)
			if got := Layout(entries, 1)[0].Dots(); got != tt.want {
				t.Errorf("dots %+v, want %+v", got, tt.want)
			}
			if !slices.Equal(entries, before) {
				t.Error("changed the sessions' order")
			}
		})
	}
}

// When one of the first five closes, the sixth becomes the shared icon's front
// dot's session, or gets the icon to itself.
func TestDotsWhenAnOlderSessionCloses(t *testing.T) {
	states := []session.State{session.Done, session.Done, session.Done, session.Done, session.Done, session.Working, session.Needs}
	var entries []Entry
	for i, s := range states {
		entries = append(entries, Entry{ID: fmt.Sprint(i), State: s, Started: t0.Add(time.Duration(i) * time.Minute)})
	}
	for closed, want := range []art.Dots{
		{Front: art.Done, Two: true, Back: art.Needs},    // seven open
		{Front: art.Working, Two: true, Back: art.Needs}, // six
		{Front: art.Needs}, // five
	} {
		open := slices.Clone(entries[closed:])
		Sort(open)
		if got := Layout(open, 5)[4].Dots(); got != want {
			t.Errorf("%d closed: dots %+v, want %+v", closed, got, want)
		}
	}
}
