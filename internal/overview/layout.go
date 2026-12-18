package overview

import (
	"cmp"
	"slices"
)

// Icon is what one of Blip's tray icons shows (TODO_0050): one session, or
// several together (every session when the tray has one icon, or the newest
// sessions when there are more of them than icons).
type Icon struct {
	Shown   bool    // whether the icon is in the tray at all
	Entries []Entry // most urgent first; a shown icon with none is Blip asleep
}

// Layout spreads sessions over at most n tray icons, by age: icon 1 shows the
// oldest session, icon 2 the next, and so on. Windows puts each new icon ID
// to the left of the ones before, so the newest session is on the left. With
// more sessions than icons, the last icon shows the newest ones together.
// With no sessions, the first icon shows Blip asleep, so his menu is always
// there. When a session closes, the newer ones move along one icon. entries
// must be sorted (Sort); an icon showing several keeps that order.
//
// TODO_0073: a session's dot moves when an older one closes; revisit if that
// bothers in use.
func Layout(entries []Entry, n int) []Icon {
	n = max(n, 1)
	icons := make([]Icon, n)
	if len(entries) == 0 {
		icons[0].Shown = true
		return icons
	}

	byAge := slices.Clone(entries)
	slices.SortStableFunc(byAge, func(a, b Entry) int {
		if c := a.Started.Compare(b.Started); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	own := len(byAge) // icons that show one session each
	if own > n {
		own = n - 1
	}
	for i := range own {
		icons[i] = Icon{Shown: true, Entries: []Entry{byAge[i]}}
	}
	if own < len(byAge) {
		newest := make(map[string]bool, len(byAge)-own)
		for _, e := range byAge[own:] {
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
