package tray

import (
	"strings"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/art"
	"github.com/RyanDBurke/blip/internal/focus"
	"github.com/RyanDBurke/blip/internal/logfile"
	"github.com/RyanDBurke/blip/internal/overview"
	"github.com/RyanDBurke/blip/internal/setup"
	"github.com/RyanDBurke/blip/internal/win"
)

const menuFlags = win.TPM_RETURNCMD | win.TPM_NONOTIFY | win.TPM_RIGHTBUTTON | win.TPM_BOTTOMALIGN

// Menu item IDs. Sessions are menuSession, menuSession+1, ... in the order
// they're listed.
const (
	menuExit = 1 + iota
	menuStartup
	menuSingleDot // the Select tray icon submenu: menuSingleDot and menuBlipWithDot
	menuBlipWithDot
	menuPerSession
	menuBlink   = 10 // the Blinking dots submenu: menuBlink + i for setup.Colors[i]
	menuSession = 100
)

// blinkLabels names each color in the Blinking dots submenu by the states it
// stands for (TODO_0075, TODO_0081).
var blinkLabels = map[setup.Color]string{
	setup.Red:    "Needs your input",
	setup.Yellow: "Thinking",
	setup.Green:  "Done or stopped",
}

// blinkDots is the dot beside each of them (TODO_0082).
var blinkDots = map[setup.Color]art.State{
	setup.Red:    art.Needs,
	setup.Yellow: art.Working,
	setup.Green:  art.Done,
}

// maxMenuTitle is how many characters of a title a menu or the popup shows.
const maxMenuTitle = 60

// AUDIT_0019: important and untested (see docs/audit.md)

// leftClick opens what icon i shows: if it's one session, its window comes to
// the front; if several, a menu asks which. If none (Blip is asleep), the full
// menu shows.
func leftClick(i int) {
	refresh() // so the icon's sessions are current
	if i < 0 || i >= len(state.slots) || !state.slots[i].view.Shown {
		return // the icon was just removed
	}
	entries := state.slots[i].view.Entries
	switch len(entries) {
	case 0:
		fullMenu()
	case 1:
		// Clicking our icon lets us take the foreground, which we need
		// before we can hand it to another window.
		win.SetForegroundWindow(state.hwnd)
		focusSession(entries[0].ClaudePID)
	default:
		dots := newMenuDots()
		defer dots.destroy() // runs after DestroyMenu
		menu, err := win.CreatePopupMenu()
		if err != nil {
			return
		}
		defer win.DestroyMenu(menu)
		addSessions(menu, entries, dots)
		pick(menu, entries)
	}
}

// fullMenu is the right-click menu: every session, then Blip's commands.
func fullMenu() {
	// AUDIT_0015: reads files on the thread that runs the menus, for every change (see docs/audit.md)
	entries := state.src.Entries()
	dots := newMenuDots()
	defer dots.destroy() // runs after DestroyMenu
	menu, err := win.CreatePopupMenu()
	if err != nil {
		return
	}
	defer win.DestroyMenu(menu)

	addSessions(menu, entries, dots)
	win.AppendMenu(menu, win.MF_SEPARATOR, 0, "")
	win.AppendMenu(menu, win.MF_GRAYED, 0, "Settings")
	addIconMenu(menu, dots)
	perSessionFlags := uint32(win.MF_STRING)
	if state.perSession {
		perSessionFlags |= win.MF_CHECKED
	}
	win.AppendMenu(menu, perSessionFlags, menuPerSession, "One icon per session")
	addBlinkMenu(menu, dots)
	startupFlags := uint32(win.MF_STRING)
	if setup.StartsWithWindows(state.exe) {
		startupFlags |= win.MF_CHECKED
	}
	win.AppendMenu(menu, startupFlags, menuStartup, "Start with Windows")
	win.AppendMenu(menu, win.MF_SEPARATOR, 0, "")
	win.AppendMenu(menu, win.MF_STRING, menuExit, "Exit")

	switch cmd := pick(menu, entries); cmd {
	case menuSingleDot:
		setShowBlip(false)
	case menuBlipWithDot:
		setShowBlip(true)
	case menuPerSession:
		setIconPerSession(!state.perSession)
	case menuStartup:
		on := !setup.StartsWithWindows(state.exe)
		if err := setup.SetStartWithWindows(state.exe, on); err != nil {
			logfile.Printf("start with windows (%v): %v", on, err)
		}
	case menuExit:
		win.PostMessage(state.hwnd, win.WM_CLOSE, 0, 0)
	default:
		if i := int(cmd) - menuBlink; i >= 0 && i < len(setup.Colors) {
			c := setup.Colors[i]
			setBlinks(c, !state.blink[c])
		}
	}
}

// addIconMenu adds the Select tray icon submenu: just the dot, or Blip with the
// dot, each with an example and a bullet on the one in use (TODO_0084).
// Destroying menu destroys it too.
func addIconMenu(menu windows.Handle, dots *menuDots) {
	sub, err := win.CreatePopupMenu()
	if err != nil {
		return
	}
	win.AppendMenu(sub, win.MF_STRING, menuSingleDot, "Single dot")
	win.AppendMenu(sub, win.MF_STRING, menuBlipWithDot, "Blip with dot")
	inUse := uint32(menuSingleDot)
	if setup.ShowBlip() {
		inUse = menuBlipWithDot
	}
	win.CheckMenuRadioItem(sub, menuSingleDot, menuBlipWithDot, inUse)
	dots.addStyle(sub, menuSingleDot, art.DotOnly, inUse == menuSingleDot)
	dots.addStyle(sub, menuBlipWithDot, art.BlipAndDot, inUse == menuBlipWithDot)
	if win.AppendMenu(menu, win.MF_POPUP, uintptr(sub), "Select tray icon") != nil {
		win.DestroyMenu(sub)
	}
}

// addBlinkMenu adds the Blinking dots submenu: a ticked item for each dot
// color that blinks (TODO_0075). Destroying menu destroys it too.
func addBlinkMenu(menu windows.Handle, dots *menuDots) {
	sub, err := win.CreatePopupMenu()
	if err != nil {
		return
	}
	for i, c := range setup.Colors {
		flags := uint32(win.MF_STRING)
		if state.blink[c] {
			flags |= win.MF_CHECKED
		}
		win.AppendMenu(sub, flags, uintptr(menuBlink+i), blinkLabels[c])
		dots.addTicked(sub, uint32(menuBlink+i), blinkDots[c], state.blink[c])
	}
	if win.AppendMenu(menu, win.MF_POPUP, uintptr(sub), "Blinking dots") != nil {
		win.DestroyMenu(sub)
	}
}

// setBlinks turns blinking on or off for one dot color (TODO_0075),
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

// setShowBlip switches the tray icon between just the dot and Blip with the
// dot (TODO_0065, TODO_0071), remembering the choice and applying it at once.
func setShowBlip(on bool) {
	if on == setup.ShowBlip() {
		return // picked the one already in use
	}
	if err := setup.SetShowBlip(on); err != nil {
		logfile.Printf("show blip (%v): %v", on, err)
		return
	}
	rebuildIcons()
}

// taskbarChanged redraws the icons if the taskbar went from dark to light or
// back, so the dot's ring keeps standing out (TODO_0080).
func taskbarChanged() {
	light := setup.LightTaskbar()
	if light == state.lightBar {
		return
	}
	state.lightBar = light
	rebuildIcons()
}

// rebuildIcons draws the icons again for the current style and taskbar and
// swaps them in at once. If they can't be built, the old ones stay.
func rebuildIcons() {
	icons, err := makeIcons()
	if err != nil {
		logfile.Printf("build icons: %v", err)
		return
	}
	old := state.icons
	state.icons = icons
	// Every style and ring has the same frames per state, so the pulse carries on.
	for i := range state.slots {
		if state.slots[i].added {
			updateIcon(i)
		}
	}
	old.Destroy()
}

// setIconPerSession switches between an icon for each session and one icon
// for all of them (TODO_0050), remembering the choice and applying it at once.
func setIconPerSession(on bool) {
	if err := setup.SetIconPerSession(on); err != nil {
		logfile.Printf("icon per session (%v): %v", on, err)
		return
	}
	state.perSession = on
	refresh()
}

// addSessions lists the sessions under Sessions and Status headings, each with
// its dot. A session whose claude.exe isn't known can't be opened, so it's
// shown grayed out.
func addSessions(menu windows.Handle, entries []overview.Entry, dots *menuDots) {
	// Windows menus have no real headings: a grayed item stands in. Text after a
	// tab goes in a second column.
	win.AppendMenu(menu, win.MF_GRAYED, 0, "Sessions\tStatus")
	if len(entries) == 0 {
		win.AppendMenu(menu, win.MF_GRAYED, 0, overview.NoSessions+"\t"+overview.Sleeping)
	}
	for i, e := range entries {
		flags := uint32(win.MF_STRING)
		if e.ClaudePID == 0 {
			flags |= win.MF_GRAYED
		}
		// AUDIT_0006: panics if s has a zero character, and titles come from outside (see docs/audit.md)
		win.AppendMenu(menu, flags, uintptr(menuSession+i), menuText(shortTitle(e))+"\t"+e.Status())
		dots.add(menu, uint32(menuSession+i), overview.Overall([]overview.Entry{e}))
	}
}

// pick shows a menu at the mouse pointer and returns the chosen item's ID
// (0 if dismissed). If a session was chosen, its window is brought forward.
func pick(menu windows.Handle, entries []overview.Entry) uint32 {
	pt, err := win.GetCursorPos()
	if err != nil {
		return 0
	}
	// Windows quirk: the menu only closes when you click elsewhere if our
	// window is in the foreground first, and it needs a message afterward.
	win.SetForegroundWindow(state.hwnd)
	cmd := win.TrackPopupMenu(menu, menuFlags, pt.X, pt.Y, state.hwnd)
	win.PostMessage(state.hwnd, win.WM_NULL, 0, 0)

	if i := int(cmd) - menuSession; i >= 0 && i < len(entries) {
		focusSession(entries[i].ClaudePID)
	}
	return cmd
}

// focusSession brings a session's window forward, logging why if it can't.
func focusSession(pid uint32) {
	if err := focus.Session(pid); err != nil {
		logfile.Printf("focus claude.exe %d: %v", pid, err)
	}
}

// shortTitle is a session's title, cut to fit a menu or the hover popup.
func shortTitle(e overview.Entry) string {
	if r := []rune(e.Title); len(r) > maxMenuTitle {
		return string(r[:maxMenuTitle-1]) + "…"
	}
	return e.Title
}

// menuText escapes s for a menu item: "&" would otherwise underline the next
// letter as a keyboard shortcut, and a tab would start the second column.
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
