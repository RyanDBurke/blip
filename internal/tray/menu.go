package tray

import (
	"os"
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
	menuClear
	menuIcons
	menuStartup
	menuShowBlip
	menuPerSession
	menuBlink   = 10 // the Blinking dots submenu: menuBlink + i for setup.Colors[i]
	menuSession = 100
)

// blinkLabels names each color in the Blinking dots submenu (TODO_0075).
var blinkLabels = map[setup.Color]string{
	setup.Green:  "Green (done)",
	setup.Yellow: "Yellow (working)",
	setup.Red:    "Red (needs you)",
}

// maxMenuTitle is how many characters of a title a menu shows.
const maxMenuTitle = 60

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
		menu, err := win.CreatePopupMenu()
		if err != nil {
			return
		}
		defer win.DestroyMenu(menu)
		addSessions(menu, entries)
		pick(menu, entries)
	}
}

// fullMenu is the right-click menu: every session, then Blip's commands.
func fullMenu() {
	entries := state.src.Entries()
	menu, err := win.CreatePopupMenu()
	if err != nil {
		return
	}
	defer win.DestroyMenu(menu)

	if len(entries) > 0 {
		addSessions(menu, entries)
		win.AppendMenu(menu, win.MF_SEPARATOR, 0, "")
	}
	clearFlags := uint32(win.MF_GRAYED)
	for _, e := range entries {
		if overview.Finished(e.State) {
			clearFlags = win.MF_STRING
		}
	}
	win.AppendMenu(menu, clearFlags, menuClear, "Clear finished")
	win.AppendMenu(menu, win.MF_STRING, menuIcons, "Open icons folder")
	blipFlags := uint32(win.MF_STRING)
	if setup.ShowBlip() {
		blipFlags |= win.MF_CHECKED
	}
	win.AppendMenu(menu, blipFlags, menuShowBlip, "Show Blip")
	perSessionFlags := uint32(win.MF_STRING)
	if state.perSession {
		perSessionFlags |= win.MF_CHECKED
	}
	win.AppendMenu(menu, perSessionFlags, menuPerSession, "One icon per session")
	addBlinkMenu(menu)
	startupFlags := uint32(win.MF_STRING)
	if setup.StartsWithWindows(state.exe) {
		startupFlags |= win.MF_CHECKED
	}
	win.AppendMenu(menu, startupFlags, menuStartup, "Start with Windows")
	win.AppendMenu(menu, win.MF_SEPARATOR, 0, "")
	win.AppendMenu(menu, win.MF_STRING, menuExit, "Exit")

	switch cmd := pick(menu, entries); cmd {
	case menuClear:
		state.src.ClearFinished()
		refresh()
	case menuIcons:
		openFolder(state.iconsDir)
	case menuShowBlip:
		setShowBlip(!setup.ShowBlip())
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

// addBlinkMenu adds the Blinking dots submenu: a ticked item for each dot
// color that blinks (TODO_0075). Destroying menu destroys it too.
func addBlinkMenu(menu windows.Handle) {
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
// dot (TODO_0065, TODO_0071): it remembers the choice, builds the new icons
// and swaps them in at once. If the icons can't be built, the old ones stay.
func setShowBlip(on bool) {
	if err := setup.SetShowBlip(on); err != nil {
		logfile.Printf("show blip (%v): %v", on, err)
		return
	}
	style := art.DotOnly
	if on {
		style = art.BlipAndDot
	}
	icons, err := state.makeIcons(style)
	if err != nil {
		logfile.Printf("icons for style %d: %v", style, err)
		return
	}
	old := state.icons
	state.icons = icons
	// Both styles have the same frames per state, so the pulse carries on.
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

// addSessions lists the sessions as menu items. A session whose claude.exe
// isn't known can't be opened, so it's shown greyed out.
func addSessions(menu windows.Handle, entries []overview.Entry) {
	for i, e := range entries {
		flags := uint32(win.MF_STRING)
		if e.ClaudePID == 0 {
			flags |= win.MF_GRAYED
		}
		title := e.Title
		if r := []rune(title); len(r) > maxMenuTitle {
			title = string(r[:maxMenuTitle-1]) + "…"
		}
		e.Title = title
		win.AppendMenu(menu, flags, uintptr(menuSession+i), menuText(e.Line()))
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
	// window is in the foreground first, and it needs a message afterwards.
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

// menuText escapes s for a menu item: "&" would otherwise underline the next
// letter as a keyboard shortcut.
func menuText(s string) string {
	return strings.ReplaceAll(s, "&", "&&")
}

// openFolder opens a folder in File Explorer, creating it first if needed.
func openFolder(dir string) {
	if dir == "" || os.MkdirAll(dir, 0o755) != nil {
		return
	}
	windows.ShellExecute(0, windows.StringToUTF16Ptr("open"), windows.StringToUTF16Ptr(dir), nil, nil, windows.SW_SHOWNORMAL)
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
