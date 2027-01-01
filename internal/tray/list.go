package tray

import (
	"fmt"
	"image/color"
	"math"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/art"
	"github.com/RyanDBurke/blip/internal/overview"
	"github.com/RyanDBurke/blip/internal/prefs"
	"github.com/RyanDBurke/blip/internal/win"
)

// What the session list and the menu say, their colors and where they go, apart
// from Windows so that it can be tested.

// maxSessions is how many sessions a list or menu shows before "+N more", so
// that it fits the screen, with Blip's settings below them in the menu.
const maxSessions = 15

// rowKind is what a row is for.
type rowKind int

const (
	sessionRow rowKind = iota
	moreRow            // "+N more"

	// The menu's settings.
	perSessionRow
	startupRow
	blinkRow
	zoomRow
	exitRow
)

// listRow is a row of the list or the menu: one session, or one of the menu's
// settings. It stays the same one for as long as the list is open.
type listRow struct {
	kind  rowKind
	title string
	line  bool // there's a line above it

	// A session's.
	id     string // session ID, or "" for the row that says there are none
	status string
	state  art.State // its dot
	gray   bool      // can't be opened

	// A setting's.
	on    bool     // the switch is on
	blink blinking // the dots with an outline
	zoom  zooming
	part  int // which of its controls the mouse or keyboard is on, from 1; 0 is none
}

// text is the row as screen readers read it.
func (r listRow) text() string {
	onOff := func(on bool) string {
		if on {
			return ", on"
		}
		return ", off"
	}
	switch r.kind {
	case moreRow, exitRow:
		return r.title
	case perSessionRow, startupRow:
		return r.title + onOff(r.on)
	case blinkRow:
		if r.part == 0 {
			return r.title
		}
		return r.title + ", " + blinkLabels[prefs.Colors[r.part-1]] + onOff(r.blink[r.part-1])
	case zoomRow:
		return fmt.Sprintf("%s, %d%%, Left and Right change it", r.title, r.zoom.now)
	}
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

// newRows is the session rows of a list that's opening, at most limit of them, and how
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
		} else if r.id != "" { // a session, so not a setting
			r.status, r.state, r.gray = overview.Closed, art.Sleeping, true
		}
		updated[i] = r
	}
	return updated
}

// listColors is what the list draws with. The background and highlight are
// close to those of Windows' menus. The dots' own colors are too faint for text, so the
// statuses use shades of them that are easy to read, highlighted or not.
type listColors struct {
	back, mark, text         color.NRGBA
	gray, red, yellow, green color.NRGBA

	line    color.NRGBA // between groups of rows
	control color.NRGBA // outlines, and switches that are off
	hot     color.NRGBA // the control the mouse or keyboard is on
}

func colors(light bool) listColors {
	if light {
		return listColors{
			back: color.NRGBA{0xF9, 0xF9, 0xF9, 0xFF}, mark: color.NRGBA{0xE6, 0xE6, 0xE6, 0xFF},
			text: color.NRGBA{0x1A, 0x1A, 0x1A, 0xFF}, gray: color.NRGBA{0x66, 0x66, 0x66, 0xFF},
			red: color.NRGBA{0xB3, 0x26, 0x1E, 0xFF}, yellow: color.NRGBA{0x7A, 0x52, 0x00, 0xFF},
			green: color.NRGBA{0x0B, 0x6B, 0x35, 0xFF},
			line:  color.NRGBA{0xDD, 0xDD, 0xDD, 0xFF}, control: color.NRGBA{0x77, 0x77, 0x77, 0xFF},
			hot: color.NRGBA{0xCC, 0xCC, 0xCC, 0xFF},
		}
	}
	return listColors{
		back: color.NRGBA{0x2C, 0x2C, 0x2C, 0xFF}, mark: color.NRGBA{0x40, 0x40, 0x40, 0xFF},
		text: color.NRGBA{0xFF, 0xFF, 0xFF, 0xFF}, gray: color.NRGBA{0xB0, 0xB0, 0xB0, 0xFF},
		red: color.NRGBA{0xFF, 0x8A, 0x80, 0xFF}, yellow: color.NRGBA{0xFF, 0xCF, 0x4D, 0xFF},
		green: color.NRGBA{0x6F, 0xDC, 0x9A, 0xFF},
		line:  color.NRGBA{0x44, 0x44, 0x44, 0xFF}, control: color.NRGBA{0x9A, 0x9A, 0x9A, 0xFF},
		hot: color.NRGBA{0x5E, 0x5E, 0x5E, 0xFF},
	}
}

// contrast is how well two colors stand out from each other, from 1 to 21, as
// the web's accessibility guidelines (WCAG) work it out.
func contrast(a, b color.NRGBA) float64 {
	light := func(c color.NRGBA) float64 {
		part := func(v uint8) float64 {
			f := float64(v) / 255
			if f <= 0.04045 {
				return f / 12.92
			}
			return math.Pow((f+0.055)/1.055, 2.4)
		}
		return 0.2126*part(c.R) + 0.7152*part(c.G) + 0.0722*part(c.B)
	}
	x, y := light(a), light(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// switchOn is the color of a switch that's on: the accent color, unless it
// would hardly show on a row. Then it's the text's.
func (p listColors) switchOn(accent color.NRGBA) color.NRGBA {
	if min(contrast(accent, p.back), contrast(accent, p.mark)) < 3 {
		return p.text
	}
	return accent
}

// status is the color of a row's status: its dot's, or gray if the row is
// grayed.
func (p listColors) status(r listRow) color.NRGBA {
	if r.gray {
		return p.gray
	}
	switch r.state {
	case art.Needs:
		return p.red
	case art.Working:
		return p.yellow
	case art.Done, art.Stopped:
		return p.green
	}
	return p.gray
}

// roundedBox is a w×h box with rounded corners, as pixels for win.Canvas's
// Picture. The pixels its edge crosses are a mix of both colors, which makes
// the corners smooth; Windows' own RoundRect leaves them jagged.
func roundedBox(w, h, radius int, box, back color.NRGBA) []byte {
	return outlinedBox(w, h, radius, 0, box, box, back)
}

// outlinedBox is roundedBox with an edge of another color, line pixels thick,
// inside its w×h.
func outlinedBox(w, h, radius, line int, box, edge, back color.NRGBA) []byte {
	// covers is how much of a pixel is in the box, less a margin on every side.
	covers := func(x, y, margin int) float64 {
		r := float64(radius - margin)
		// How far the pixel's middle is into a corner, along one side.
		into := func(i, size int) float64 {
			mid := float64(i-margin) + 0.5
			return max(0, r-mid, mid-(float64(size-2*margin)-r))
		}
		return max(0, min(1, r+0.5-math.Hypot(into(x, w), into(y, h))))
	}
	pix := make([]byte, 0, w*h*4)
	for y := range h {
		for x := range w {
			outer, inner := covers(x, y, 0), covers(x, y, line)
			mix := func(box, edge, back uint8) byte {
				return byte(math.Round(float64(box)*inner + float64(edge)*(outer-inner) + float64(back)*(1-outer)))
			}
			pix = append(pix, mix(box.B, edge.B, back.B), mix(box.G, edge.G, back.G), mix(box.R, edge.R, back.R), 0xFF)
		}
	}
	return pix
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
