package tray

import (
	"fmt"
	"image/color"
	"slices"
	"strings"

	"github.com/RyanDBurke/blip/internal/art"
	"github.com/RyanDBurke/blip/internal/focus"
	"github.com/RyanDBurke/blip/internal/logfile"
	"github.com/RyanDBurke/blip/internal/overview"
	"github.com/RyanDBurke/blip/internal/setup"
	"github.com/RyanDBurke/blip/internal/win"
)

// The right-click menu is the session list with every session in it and Blip's
// settings below them, in the same window (listwindow.go). This file has its
// settings, and what clicking an icon does.

// blinkLabels names each color under Blinking dots by the states it stands for.
var blinkLabels = map[setup.Color]string{
	setup.Red:    "Needs your input or API error",
	setup.Yellow: "Thinking",
	setup.Green:  "Done or stopped",
}

// blinkDots is the dot for each of them.
var blinkDots = map[setup.Color]art.State{
	setup.Red:    art.Needs,
	setup.Yellow: art.Working,
	setup.Green:  art.Done,
}

// maxMenuTitle is how many characters of a title a menu or the session list shows.
const maxMenuTitle = 60

// settings is what the menu's settings rows show.
type settings struct {
	perSession bool
	startup    bool
	blink      blinking
	zoom       zooming
}

// blinking says which dot colors blink, by setup.Color.
type blinking [3]bool

// settingRows is the menu's rows below the sessions.
func settingRows(s settings) []listRow {
	return []listRow{
		{kind: perSessionRow, title: "One icon per session", on: s.perSession, line: true},
		{kind: startupRow, title: "Start with Windows", on: s.startup},
		{kind: blinkRow, title: "Blinking dots", blink: s.blink},
		{kind: zoomRow, title: "Zoom", zoom: s.zoom},
		{kind: exitRow, title: "Exit", line: true},
	}
}

// currentSettings is the settings as they are now.
func currentSettings() settings {
	s := settings{perSession: state.perSession, startup: setup.StartsWithWindows(state.exe), zoom: list.zoom}
	for _, c := range setup.Colors {
		s.blink[c] = state.blink[c]
	}
	return s
}

// withSettings is rows with the settings below the sessions brought up to date.
// The mouse or keyboard stays on the control it's on.
func withSettings(rows []listRow, s settings) []listRow {
	now := settingRows(s)
	updated := slices.Clone(rows)
	first := len(rows) - len(now)
	for i, r := range now {
		r.part = rows[first+i].part
		updated[first+i] = r
	}
	return updated
}

// Issue #57: important and untested

// leftClick opens what icon i shows: if it's one session, its window comes to
// the front; if several, the session list asks which. If none (Blip is asleep),
// the menu shows.
func leftClick(i int) {
	refresh() // so the icon's sessions are current
	if i < 0 || i >= len(state.slots) || !state.slots[i].view.Shown {
		return // the icon was just removed
	}
	entries := state.slots[i].view.Entries
	switch len(entries) {
	case 0:
		openMenu(i)
	case 1:
		closeList()
		// Clicking our icon lets us take the foreground, which we need
		// before we can hand it to another window.
		win.SetForegroundWindow(state.hwnd)
		focusSession(entries[0])
	default:
		if err := openList(i, false, true); err != nil {
			logfile.Printf("session list: %v; using a Windows menu", err)
			windowsMenu(entries)
		}
	}
}

// openMenu shows the right-click menu by icon i.
func openMenu(i int) {
	refresh()
	if err := openList(i, true, true); err != nil {
		logfile.Printf("menu: %v; using a Windows menu", err)
		windowsMenu(state.src.Entries())
	}
}

// activate does what clicking row i does, or choosing it with the keyboard.
func activate(i int) {
	if i < 0 || i >= len(list.rows) {
		return
	}
	switch r := list.rows[i]; r.kind {
	case sessionRow:
		openRow(i)
	case perSessionRow:
		setIconPerSession(!state.perSession)
	case startupRow:
		on := !setup.StartsWithWindows(state.exe)
		if err := setup.SetStartWithWindows(state.exe, on); err != nil {
			logfile.Printf("start with windows (%v): %v", on, err)
		}
	case blinkRow:
		if r.part > 0 {
			c := setup.Colors[r.part-1]
			setBlinks(c, !state.blink[c])
		}
	case zoomRow:
		switch r.part {
		case zoomOut:
			changeZoom(-1)
		case zoomIn:
			changeZoom(1)
		}
	case exitRow:
		closeList()
		win.PostMessage(state.hwnd, win.WM_CLOSE, 0, 0)
	}
	if list.open && list.menu {
		changeRows(withSettings(list.rows, currentSettings()))
	}
}

// setBlinks turns blinking on or off for one dot color,
// remembering the choice and applying it at once.
func setBlinks(c setup.Color, on bool) {
	if err := setup.SetBlinks(c, on); err != nil {
		logfile.Printf("blink %s (%v): %v", blinkLabels[c], on, err)
		return
	}
	state.blink[c] = on
	pulse() // starts the timer, or stops it if nothing shown blinks now
	// A dot that just stopped blinking may be on its dim frame: show the
	// bright one. One that just started joins the others' blink.
	for i := range state.slots {
		if state.slots[i].added {
			updateIcon(i)
		}
	}
}

// followTaskbar swaps the icons if the taskbar went from dark to light or back,
// so the dot's ring keeps standing out, or if the display scaling changed, so
// they stay sharp. An open list has the old scaling's size, so it closes.
func followTaskbar() {
	light, dpi := setup.LightTaskbar(), screenDPI()
	if light == state.lightBar && dpi == state.dpi {
		return
	}
	if dpi != state.dpi {
		closeList()
	}
	state.lightBar, state.dpi = light, dpi
	rebuildIcons()
}

// screenDPI is the display scaling the taskbar has now: 96 is 100%. If Windows
// won't say, it's what it was.
func screenDPI() int {
	dpi, err := win.ScreenDPI()
	if err != nil {
		return max(96, state.dpi)
	}
	return dpi
}

// rebuildIcons makes the icons again for the taskbar's color and size, and swaps
// them in at once. If they can't be built, the old ones stay.
func rebuildIcons() {
	icons, err := makeIcons()
	if err != nil {
		logfile.Printf("build icons: %v", err)
		return
	}
	old := state.icons
	state.icons = icons
	// Both rings have the same frames per state, so the pulse carries on.
	for i := range state.slots {
		if state.slots[i].added {
			updateIcon(i)
		}
	}
	old.Destroy()
}

// setIconPerSession switches between an icon for each session and one icon
// for all of them, remembering the choice and applying it at once.
func setIconPerSession(on bool) {
	if err := setup.SetIconPerSession(on); err != nil {
		logfile.Printf("icon per session (%v): %v", on, err)
		return
	}
	state.perSession = on
	refresh()
}

// Windows menu item IDs. Sessions are menuSession, menuSession+1, ... in the
// order they're listed.
const (
	menuExit    = 1
	menuSession = 100
)

// windowsMenu shows sessions and Exit in a plain Windows menu at the mouse
// pointer, and does what's chosen. It's for when Blip's own window can't be
// shown, so that he can still be used and closed.
func windowsMenu(entries []overview.Entry) {
	menu, err := win.CreatePopupMenu()
	if err != nil {
		return
	}
	defer win.DestroyMenu(menu)
	rows, more := newRows(entries, maxSessions)
	for i, r := range rows {
		flags := uint32(win.MF_STRING)
		if r.gray {
			flags |= win.MF_GRAYED
		}
		win.AppendMenu(menu, flags, uintptr(menuSession+i), menuText(r.title)+"\t"+r.status)
	}
	if more > 0 {
		win.AppendMenu(menu, win.MF_GRAYED, 0, overview.More(more))
	}
	win.AppendMenu(menu, win.MF_SEPARATOR, 0, "")
	win.AppendMenu(menu, win.MF_STRING, menuExit, "Exit")

	pt, err := win.GetCursorPos()
	if err != nil {
		return
	}
	// Windows quirk: the menu only closes when you click elsewhere if our
	// window is in the foreground first, and it needs a message afterward.
	win.SetForegroundWindow(state.hwnd)
	cmd := win.TrackPopupMenu(menu, win.TPM_RETURNCMD|win.TPM_NONOTIFY|win.TPM_RIGHTBUTTON|win.TPM_BOTTOMALIGN,
		pt.X, pt.Y, state.hwnd)
	win.PostMessage(state.hwnd, win.WM_NULL, 0, 0)

	if cmd == menuExit {
		win.PostMessage(state.hwnd, win.WM_CLOSE, 0, 0)
	} else if i := int(cmd) - menuSession; i >= 0 && i < len(entries) {
		focusSession(entries[i])
	}
}

// focusSession brings a session's window forward, logging why if it can't. One
// in the Claude desktop app is then opened there. The app's window may be hidden,
// or its session in WSL, so not finding a window is no error for those.
func focusSession(e overview.Entry) {
	err := focus.Session(e.ClaudePID, Crash)
	if e.AppSession != "" {
		focus.AppSession(e.AppSession, Crash)
	} else if err != nil {
		logfile.Printf("focus process %d: %v", e.ClaudePID, err)
	}
}

// shortTitle is a session's title, cut to fit a menu or the session list.
func shortTitle(e overview.Entry) string {
	if r := []rune(e.Title); len(r) > maxMenuTitle {
		return string(r[:maxMenuTitle-1]) + "…"
	}
	return e.Title
}

// menuText escapes s for a Windows menu item: "&" would otherwise underline the
// next letter as a keyboard shortcut, and a tab would start the second column.
func menuText(s string) string {
	return strings.NewReplacer("&", "&&", "\t", " ").Replace(s)
}

// pinOnce puts each of Blip's icons on the taskbar, next to the ^ overflow,
// the first time it appears (Windows puts new tray icons in the overflow);
// see setup.PinOnce. Windows only records an icon shortly after it first
// appears, so this is retried on each refresh for a while. After that, where
// the icon sits is up to the user.
func pinOnce() {
	if state.exe == "" {
		return
	}
	for i := range state.slots {
		sl := &state.slots[i]
		if !sl.added || sl.pinned || sl.pinTries >= pinTries {
			continue
		}
		sl.pinTries++
		sl.pinned = setup.PinOnce(state.exe, uint32(i+1))
	}
}

// controls is where the things to click are in a row that has several, from
// left to right, in a list of the given width.
func controls(k rowKind, width int) []span {
	gap := scaled(controlGap)
	switch k {
	case blinkRow:
	case zoomRow: // − and +, with the zoom between them
		w := scaled(buttonWidth)
		in := width - scaled(listPad) - w
		return []span{{in - 2*gap - scaled(zoomTextWidth) - w, w}, {in, w}}
	default:
		return nil
	}
	w := scaled(chipWidth)
	spans := make([]span, len(setup.Colors))
	x := width - scaled(listPad) - len(spans)*w - (len(spans)-1)*gap
	for i := range spans {
		spans[i] = span{x, w}
		x += w + gap
	}
	return spans
}

// The Zoom row's controls, as controlAt numbers them.
const (
	zoomOut = 1
	zoomIn  = 2
)

// span is a stretch of a row.
type span struct{ x, w int }

// controlAt is which of a row's controls is at x, from 1, or 0 for none.
func controlAt(k rowKind, x, width int) int {
	for i, s := range controls(k, width) {
		if x >= s.x && x < s.x+s.w {
			return i + 1
		}
	}
	return 0
}

// settingWidth is how much room a settings row's title and controls need.
func settingWidth(c win.Canvas, r listRow) int {
	title, _ := c.TextSize(r.title)
	needed := 2*scaled(listPad) + scaled(listColGap)
	switch r.kind {
	case exitRow:
		return needed + title
	case blinkRow, zoomRow:
		if r.kind == blinkRow {
			for _, l := range blinkLabels {
				w, _ := c.TextSize(l)
				title = max(title, w)
			}
		}
		first := controls(r.kind, 0)[0] // left of 0 by the controls and the margin
		return scaled(listPad) + title + scaled(listColGap) - first.x
	}
	return needed + title + scaled(switchWidth)
}

// drawSetting draws a settings row's title and controls, on a row that starts
// at top and has the color back.
func drawSetting(c win.Canvas, r listRow, top int, back color.NRGBA) {
	pal, width := colors(list.light), listWidth()
	title := r.title
	if r.kind == blinkRow && r.part > 0 {
		title = blinkLabels[setup.Colors[r.part-1]] // says what the dot stands for
	}
	c.Text(scaled(listPad), textTop(top), width-2*scaled(listPad), title, pal.text)

	switch r.kind {
	case perSessionRow, startupRow:
		w, h, knob := scaled(switchWidth), scaled(switchHeight), scaled(switchKnob)
		x, y, margin := width-scaled(listPad)-w, top+(list.rowHeight-h)/2, (h-knob)/2
		fill, edge, knobColor, knobX := back, pal.control, pal.control, x+margin
		if r.on {
			fill, edge, knobColor, knobX = pal.text, pal.text, back, x+w-margin-knob
		}
		drawBox(c, x, y, w, h, h/2, fill, edge, back)
		drawBox(c, knobX, y+margin, knob, knob, knob/2, knobColor, knobColor, fill)
	case blinkRow:
		h, dot := scaled(controlHeight), win.SmallIconSize(list.dpi)
		y := top + (list.rowHeight-h)/2
		for i, s := range controls(r.kind, width) {
			fill, edge := back, back
			if r.part == i+1 {
				fill, edge = pal.hot, pal.hot
			}
			if r.blink[i] {
				edge = pal.control
			}
			drawBox(c, s.x, y, s.w, h, scaled(listRound), fill, edge, back)
			c.Icon(s.x+(s.w-dot)/2, top+(list.rowHeight-dot)/2, dot, listDot(blinkDots[setup.Colors[i]]))
		}
	case zoomRow:
		h := scaled(controlHeight)
		y := top + (list.rowHeight-h)/2
		buttons := controls(r.kind, width)
		for i, s := range buttons {
			fill, edge, sign := back, pal.control, pal.text
			switch by := 2*i - 1; { // -1 for −, 1 for +
			case r.zoom.step(by) == r.zoom.now:
				edge, sign = pal.line, pal.control // can't go further
			case r.part == i+1:
				fill = pal.hot
			}
			drawBox(c, s.x, y, s.w, h, scaled(listRound), fill, edge, back)
			drawSign(c, s.x+s.w/2, y+h/2, i+1 == zoomIn, sign)
		}
		now := fmt.Sprintf("%d%%", r.zoom.now)
		w, _ := c.TextSize(now)
		left, right := buttons[0].x+buttons[0].w, buttons[1].x
		c.Text((left+right-w)/2, textTop(top), w, now, pal.text)
	}
}

// drawSign draws a − or a + with its middle at x, y.
func drawSign(c win.Canvas, x, y int, plus bool, col color.NRGBA) {
	arm, line := scaled(5), max(1, scaled(1)) // the line is the same on both sides of the middle
	x, y = x-line/2, y-line/2
	c.Fill(x-arm, y, 2*arm+line, line, col)
	if plus {
		c.Fill(x, y-arm, line, 2*arm+line, col)
	}
}

// drawBox draws a box with rounded corners and a thin edge around it.
func drawBox(c win.Canvas, x, y, w, h, radius int, fill, edge, back color.NRGBA) {
	c.Picture(x, y, w, h, outlinedBox(w, h, radius, max(1, scaled(1)), fill, edge, back))
}
