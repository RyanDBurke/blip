package tray

import (
	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/art"
	"github.com/RyanDBurke/blip/internal/overview"
	"github.com/RyanDBurke/blip/internal/win"
)

// What the session list says and where it goes, apart from Windows so that it
// can be tested.

// maxSessions is how many sessions a list or menu shows before "+N more", so
// that it fits the screen, with Blip's settings below them in the menu.
const maxSessions = 15

// listRow is one session in the list. It stays the same session for as long as
// the list is open.
type listRow struct {
	id            string // session ID, or "" for the row that says there are none
	title, status string
	state         art.State // its dot
	gray          bool      // can't be opened
}

// text is the row as screen readers read it.
func (r listRow) text() string {
	s := r.title + ", " + r.status
	if r.gray && r.id != "" {
		s += ", can't be opened"
	}
	return s
}

// canOpen reports whether clicking a session can open it. The Claude desktop
// app's sessions in WSL have no process Blip knows, but the app can open them.
func canOpen(e overview.Entry) bool {
	return e.ClaudePID != 0 || e.AppSession != ""
}

// rowFor is a session's row.
func rowFor(e overview.Entry) listRow {
	return listRow{id: e.ID, title: shortTitle(e), status: e.Status(),
		state: overview.Overall([]overview.Entry{e}), gray: !canOpen(e)}
}

// newRows is the rows of a list that's opening, at most limit of them, and how
// many more sessions there are.
func newRows(entries []overview.Entry, limit int) (rows []listRow, more int) {
	if len(entries) == 0 {
		return []listRow{{title: overview.NoSessions, status: overview.Sleeping, state: art.Sleeping, gray: true}}, 0
	}
	n := min(len(entries), limit)
	for _, e := range entries[:n] {
		rows = append(rows, rowFor(e))
	}
	return rows, len(entries) - n
}

// updateRows is an open list's rows brought up to date from all sessions, not
// just its icon's, since a session can move to another icon. No row moves,
// comes or goes, so a click always opens the session the user aimed at.
func updateRows(rows []listRow, all []overview.Entry) []listRow {
	byID := make(map[string]overview.Entry, len(all))
	for _, e := range all {
		byID[e.ID] = e
	}
	updated := make([]listRow, len(rows))
	for i, r := range rows {
		if e, ok := byID[r.id]; ok {
			r = rowFor(e)
		} else if r.id != "" {
			r.status, r.state, r.gray = overview.Closed, art.Sleeping, true
		}
		updated[i] = r
	}
	return updated
}

// rowsThatFit is how many of a number of sessions a list has room for in space
// pixels: at most maxSessions and at least 1. extra is the height of
// everything but the rows. If some don't fit, "+N more" takes a row's height.
func rowsThatFit(sessions, space, rowHeight, extra int) int {
	if sessions <= maxSessions && extra+sessions*rowHeight <= space {
		return max(1, sessions)
	}
	return max(1, min(sessions, maxSessions, (space-extra)/rowHeight-1))
}

// besideTaskbar reports whether an icon is on a taskbar at the left or right
// of its screen.
func besideTaskbar(icon, work windows.Rect) bool {
	x := (icon.Left + icon.Right) / 2
	return x < work.Left || x >= work.Right
}

// listSpace is how high a list for an icon can be without covering it.
func listSpace(icon, work windows.Rect, gap int) int {
	if besideTaskbar(icon, work) {
		return int(work.Bottom-work.Top) - 2*gap
	}
	above := int(min(icon.Top, work.Bottom) - work.Top)
	below := int(work.Bottom - max(icon.Bottom, work.Top))
	return max(above, below) - 2*gap
}

// placeList is where a w×h list goes: centered over the icon, clear of the
// taskbar, or under the icon if there's no room above (a taskbar at the top).
// With the taskbar at the left or right, it goes beside the icon. It always
// starts on the screen, and ends there too if it's no bigger.
func placeList(icon, work windows.Rect, w, h, gap int) (x, y int) {
	x = int(icon.Left+icon.Right)/2 - w/2
	if besideTaskbar(icon, work) {
		y = int(icon.Top+icon.Bottom)/2 - h/2
	} else {
		y = int(min(icon.Top, work.Bottom)) - gap - h
		if y < int(work.Top) {
			y = int(max(icon.Bottom, work.Top)) + gap
		}
	}
	x = max(int(work.Left)+gap, min(x, int(work.Right)-gap-w))
	y = max(int(work.Top), min(y, int(work.Bottom)-h))
	return x, y
}

// keepOpen reports whether the mouse is still with a list opened by hovering:
// over its icon, over the list, or on the way from one to the other.
func keepOpen(mouse win.POINT, icon, list windows.Rect) bool {
	// The strip between them, as wide (or high) as both together.
	gap := windows.Rect{
		Left: min(icon.Left, list.Left), Right: max(icon.Right, list.Right),
		Top: min(icon.Bottom, list.Bottom), Bottom: max(icon.Top, list.Top),
	}
	if gap.Top > gap.Bottom { // side by side
		gap = windows.Rect{
			Left: min(icon.Right, list.Right), Right: max(icon.Left, list.Left),
			Top: min(icon.Top, list.Top), Bottom: max(icon.Bottom, list.Bottom),
		}
	}
	return contains(icon, mouse) || contains(list, mouse) || contains(gap, mouse)
}

// contains reports whether p is in r.
func contains(r windows.Rect, p win.POINT) bool {
	return p.X >= r.Left && p.X < r.Right && p.Y >= r.Top && p.Y < r.Bottom
}
