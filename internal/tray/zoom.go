package tray

import (
	"github.com/RyanDBurke/blip/internal/logfile"
	"github.com/RyanDBurke/blip/internal/prefs"
	"github.com/RyanDBurke/blip/internal/win"
)

// Zoom makes the session list and the menu bigger. They're drawn as they would
// be at a higher display scaling, so everything in them grows together. The
// tray icons don't change, as Windows decides how big those are.

const (
	// zoomSessions is how many sessions the menu must have room for at a zoom,
	// with "+N more" and the settings. If there are more, it can say so.
	zoomSessions = 5

	// zoomWidth is how wide the menu must be able to get, at 100%: enough for
	// the settings, and for a short title beside the widest status.
	zoomWidth = 360

	// stuckNear is how far, at 100% scaling, the mouse can move after a click on
	// − or + and still be on that button (see sessionList.stuck).
	stuckNear = 6
)

// zooming is what the menu's Zoom row shows.
type zooming struct {
	now  int // in percent
	most int // the biggest there's room for
}

// chooseZoom is the zoom to use for a list with the given room beside its icon:
// the one the user picked, or the biggest that fits. 100% always does.
func chooseZoom(picked, dpi, width, height int) zooming {
	z := zooming{now: 100, most: 100}
	for _, zoom := range prefs.Zooms {
		if zoom > 100 && !zoomFits(dpi*zoom/100, width, height) {
			break
		}
		z.most = zoom
		if zoom <= picked {
			z.now = zoom
		}
	}
	return z
}

// zoomFits reports whether there's room for the menu when it's drawn at dpi.
func zoomFits(dpi, width, height int) bool {
	need := 2*listTop + (zoomSessions+1)*listRowMin
	for _, r := range settingRows(settings{}) {
		need += listRowMin
		if r.line {
			need += listLine
		}
	}
	return atDPI(need, dpi) <= height && atDPI(zoomWidth, dpi) <= width &&
		atDPI(listRowMin+listLine, dpi) <= win.MaxRowHeight
}

// step is the zoom one step up (by 1) or down (by -1), or the same one if there
// is none.
func (z zooming) step(by int) int {
	for i, zoom := range prefs.Zooms {
		if next := i + by; zoom == z.now && next >= 0 && next < len(prefs.Zooms) && prefs.Zooms[next] <= z.most {
			return prefs.Zooms[next]
		}
	}
	return z.now
}

// atDPI is a size at 100% scaling in real pixels at another.
func atDPI(n, dpi int) int {
	return n * dpi / 96
}

// changeZoom makes the open menu a step bigger or smaller, remembering the
// choice. It reports whether it did.
func (t *Tray) changeZoom(by int) bool {
	l := &t.list
	to := l.zoom.step(by)
	if to == l.zoom.now {
		return false
	}
	if err := t.prefs.SetZoom(to); err != nil {
		logfile.Printf("zoom %d%%: %v", to, err)
		return false
	}
	t.zoom = to
	i, part := l.box.Chosen(), 0
	if i >= 0 {
		part = l.rows[i].part
	}
	fromEnd := len(l.rows) - i // another number of sessions may fit
	if err := t.fitList(); err != nil {
		logfile.Printf("zoom %d%%: %v", to, err)
		l.closeList()
		return false
	}
	if i >= 0 {
		l.highlight(len(l.rows)-fromEnd, part)
	}
	return true
}
