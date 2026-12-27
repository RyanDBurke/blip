package overview

import (
	"cmp"
	"slices"

	"github.com/RyanDBurke/blip/internal/art"
)

// Icon is what one of Blip's tray icons shows: one session, or
// several together (every session when the tray has one icon, or the newest
// sessions when there are more of them than icons).
type Icon struct {
	Shown   bool    // whether the icon is in the tray at all
	Entries []Entry // most urgent first; a shown icon with none is Blip asleep
}

// Dots is what the icon looks like. For one session (or none), a dot in its
// state. For several, two: the oldest session's in front, so that the front dot
// is always one particular session, and the most urgent of the others behind.
func (ic Icon) Dots() art.Dots {
	if len(ic.Entries) < 2 {
		return art.Dots{Front: Overall(ic.Entries)}
	}
	oldest := 0
	for i, e := range ic.Entries {
		if byAge(e, ic.Entries[oldest]) < 0 {
			oldest = i
		}
	}
	others := slices.Concat(ic.Entries[:oldest], ic.Entries[oldest+1:])
	return art.Dots{Front: iconFor(ic.Entries[oldest].State), Two: true, Back: Overall(others)}
}

// byAge orders sessions by when their claude.exe started, oldest first, then
// by ID.
func byAge(a, b Entry) int {
	if c := a.Started.Compare(b.Started); c != 0 {
		return c
	}
	return cmp.Compare(a.ID, b.ID)
}

// Layout spreads sessions over at most n tray icons, by age: icon 1 shows the
// oldest session, icon 2 the next, and so on. Windows puts each new icon ID
// to the left of the ones before, so the newest session is on the left. With
// more sessions than icons, the last icon shows the newest ones together.
// With no sessions, the first icon shows Blip asleep, so his menu is always
// there. entries must be sorted (Sort); an icon showing several keeps that
// order.
//
// When a session closes, the newer ones move along one icon. Leaving each on
// its own icon would look the same: Windows closes the gap an icon leaves.
func Layout(entries []Entry, n int) []Icon {
	n = max(n, 1)
	icons := make([]Icon, n)
	if len(entries) == 0 {
		icons[0].Shown = true
		return icons
	}

	oldestFirst := slices.Clone(entries)
	slices.SortStableFunc(oldestFirst, byAge)
	own := len(oldestFirst) // icons that show one session each
	if own > n {
		own = n - 1
	}
	for i := range own {
		icons[i] = Icon{Shown: true, Entries: []Entry{oldestFirst[i]}}
	}
	if own < len(oldestFirst) {
		newest := make(map[string]bool, len(oldestFirst)-own)
		for _, e := range oldestFirst[own:] {
			newest[e.ID] = true
		}
		var rest []Entry
		for _, e := range entries {
			if newest[e.ID] {
				rest = append(rest, e)
			}
		}
		icons[n-1] = Icon{Shown: true, Entries: rest}
	}
	return icons
}
