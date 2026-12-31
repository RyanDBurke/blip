// Package tray runs Blip's tray icons: a hidden window, its message loop, the
// icons themselves (one per session, or one for all of them), their clicks
// and the menu.
package tray

import (
	"fmt"
	"os"
	"runtime"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/art"
	"github.com/RyanDBurke/blip/internal/logfile"
	"github.com/RyanDBurke/blip/internal/overview"
	"github.com/RyanDBurke/blip/internal/setup"
	"github.com/RyanDBurke/blip/internal/win"
)

// Issue #60: a copy of code or a name in another package; nothing checks they match

// ClassName is the hidden window's class. `blip-tray --quit` finds the running
// copy by it.
const ClassName = "BlipTrayWindow"

const (
	// maxIcons is how many tray icons Blip shows with One icon per session
	// on: one per session up to this, and the last one
	// shows the rest when there are more. Raised from 3 to 5.
	maxIcons   = 5
	wmTray     = win.WM_APP + 1 // message Windows sends us for tray icon events
	wmRefresh  = win.WM_APP + 2 // posted by deliver: the source has read the sessions
	pulseTimer = 1              // timer ID for the blinking dots
	pinTries   = 60             // refreshes (about a second apart) to wait for Windows to record an icon
	pulseMs    = 500            // time per pulse frame
)

// Source is where the tray gets its sessions. Watch reads them and calls changed
// with every session, most urgent first: at once, whenever they may have changed,
// and at least once a second. It runs on its own goroutine, so that the windows
// never wait for the disk, and doesn't change a list it has given.
type Source interface {
	Watch(changed func([]overview.Entry))
}

// slot is one of Blip's tray icons. Slot i is the icon with ID i+1: Windows
// remembers each icon's taskbar setting and place by its ID, so the same few
// IDs are reused rather than a new one per session. Each new ID goes to the
// left of the ones before, so slot 0 is rightmost (overview.Layout).
type slot struct {
	view     overview.Icon // the sessions it shows, and whether it should be in the tray
	added    bool          // in the tray now
	shown    art.Dots      // the dot or dots it shows
	tip      string        // its hover text
	name     string        // what screen readers call it, or "" if unknown (renameIcon)
	hidden   bool          // renameIcon hid it and couldn't show it again
	pinned   bool          // PinOnce has settled
	pinTries int
}

// Tray is Blip's tray: its window, its icons and the settings they follow. Only
// the thread that called Run touches it, except for deliver.
type Tray struct {
	desk  desktop
	prefs preferences
	open  func(overview.Entry) // brings a session's window forward

	hwnd  windows.HWND
	icons *art.Icons
	src   Source

	// arrived is the newest list from src that this thread hasn't taken yet, or
	// nil. entries is the last one it took, and loaded whether there's been one.
	arrived atomic.Pointer[[]overview.Entry]
	entries []overview.Entry
	loaded  bool

	lightBar   bool                 // icons are drawn for a light taskbar
	dpi        int                  // and for this display scaling: 96 is 100%
	perSession bool                 // an icon per session, not one for all
	blink      map[setup.Color]bool // which dot colors blink
	zoom       int                  // the zoom the user picked, in percent
	slots      [maxIcons]slot
	frame      int  // which frame blinking dots show; shared, so they blink together
	pulsing    bool // the pulse timer is running
	reader     bool // a screen reader is running, so the icons' names matter

	// taskbarCreated is the message Explorer broadcasts when it starts, e.g.
	// after a crash or restart. Its tray starts empty, so we add the icons again.
	taskbarCreated uint32

	list sessionList // the session list and the menu

	exe string // this program, for Start with Windows and pinning

	crashed bool // Abandon was called: only closing still works
}

// current is the running tray, for wndProc, listProc and boxProc: Windows calls
// them as plain functions, with no way to pass a Go value. Run sets it, and
// nothing else uses it.
var current *Tray

// New makes a tray that shows the sessions src gives. Run starts it.
func New(src Source) *Tray {
	return &Tray{desk: realDesktop{}, prefs: realPreferences{}, open: focusSession,
		src: src, blink: map[setup.Color]bool{}}
}

// makeIcons builds the icons for the taskbar's color and scaling.
func (t *Tray) makeIcons() (*art.Icons, error) {
	return art.NewIcons(win.SmallIconSize(t.dpi), t.lightBar)
}

// Run shows Blip in the tray, keeps him in step with his sessions, and blocks
// until the user picks Exit or the window is closed (e.g. by `blip-tray --quit`).
func (t *Tray) Run() error {
	// Windows ties a window to the OS thread that created it, and only that
	// thread receives its messages. Go moves goroutines between threads, so
	// pin this goroutine to its thread for the life of the window.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	t.lightBar, t.dpi = t.prefs.LightTaskbar(), t.screenDPI()
	icons, err := t.makeIcons()
	if err != nil {
		return err
	}
	t.icons = icons
	defer func() { t.icons.Destroy() }()

	var inst windows.Handle
	if err := windows.GetModuleHandleEx(0, nil, &inst); err != nil {
		return fmt.Errorf("get module handle: %w", err)
	}
	className := windows.StringToUTF16Ptr(ClassName)
	wc := win.WNDCLASSEXW{
		WndProc:   windows.NewCallback(wndProc),
		Instance:  inst,
		ClassName: className,
	}
	if _, err := win.RegisterClassEx(&wc); err != nil {
		return err
	}

	// Set first, as Windows sends the window messages while creating it. It stays
	// set if this panics: the crash message needs wndProc (see Abandon).
	current = t

	// A hidden top-level window, never shown. (A message-only window would be
	// lighter, but it can't receive the TaskbarCreated broadcast that tells us
	// to re-add the icons after Explorer restarts.)
	hwnd, err := win.CreateWindowEx(0, className, windows.StringToUTF16Ptr("Blip"), 0,
		0, 0, 0, 0, 0, 0, inst)
	if err != nil {
		return err
	}
	t.hwnd = hwnd
	t.exe, _ = os.Executable()
	t.loadSettings()

	// If this fails, Blip still works; he just won't come back by himself
	// after Explorer restarts.
	t.taskbarCreated, _ = win.RegisterWindowMessage("TaskbarCreated")

	t.list.makeList(inst)

	// The first list adds the icons.
	t.watch()

	// The message loop: wait for a message, hand it to wndProc, repeat until
	// PostQuitMessage.
	var msg win.MSG
	for {
		ok, err := win.GetMessage(&msg)
		if err != nil {
			t.removeIcons()
			return err
		}
		if !ok {
			return nil
		}
		win.TranslateMessage(&msg)
		win.DispatchMessage(&msg)
	}
}

// loadSettings reads the settings that the menu can change. From then on the
// Tray's own copies are the current ones.
func (t *Tray) loadSettings() {
	t.perSession = t.prefs.IconPerSession()
	t.zoom = t.prefs.Zoom()
	for _, c := range setup.Colors {
		t.blink[c] = t.prefs.Blinks(c)
	}
}

// watch starts reading the sessions, on another goroutine.
func (t *Tray) watch() {
	go func() {
		defer logfile.Recover(Crash)
		t.src.Watch(t.deliver)
	}()
}

// deliver hands a new list of sessions to the tray's own thread. It runs on the
// source's goroutine, so it can't touch the tray itself: it leaves the list in
// arrived and posts a message. If the thread hasn't got to the last message yet,
// that one will do, and only the newest list counts.
func (t *Tray) deliver(entries []overview.Entry) {
	if t.arrived.Swap(&entries) != nil {
		return
	}
	if t.desk.PostMessage(t.hwnd, wmRefresh, 0, 0) != nil {
		t.arrived.Store(nil) // no message is on its way, so the next list must post one
	}
}

// take makes the newest list that has arrived the current one.
func (t *Tray) take() {
	if entries := t.arrived.Swap(nil); entries != nil {
		t.entries, t.loaded = *entries, true
	}
}

// refresh brings every icon up to date with the sessions: which ones each shows,
// and whether it's in the tray at all. It runs whenever a list arrives, about once
// a second or more, so it also catches a change to the taskbar that no message
// told us about, and tries again to add an icon that couldn't be (say, Blip
// started at sign-in before the taskbar was ready).
func (t *Tray) refresh() {
	t.followTaskbar()
	if !t.loaded {
		return // no sessions known isn't no sessions open
	}
	t.reader = t.desk.ScreenReader()
	n := 1
	if t.perSession {
		n = maxIcons
	}
	views := overview.Layout(t.entries, n)
	for i := range t.slots {
		var v overview.Icon // an icon past n isn't shown
		if i < len(views) {
			v = views[i]
		}
		t.setSlot(i, v)
	}
	t.pulse()
	t.pinOnce()
	t.refreshList(t.entries)
}

// setSlot makes icon i show v, changing the tray only if something changed.
func (t *Tray) setSlot(i int, v overview.Icon) {
	sl := &t.slots[i]
	dots, tip := v.Dots(), overview.Tip(v.Entries)
	changed := dots != sl.shown || tip != sl.tip
	sl.view, sl.shown, sl.tip = v, dots, tip
	switch {
	case !v.Shown:
		if sl.added {
			t.removeIcon(i)
		}
	case !sl.added:
		t.addIcon(i) // if it fails, the next refresh tries again
	case t.needsRename(i):
		t.renameIcon(i)
	case changed:
		t.updateIcon(i)
	}
}

// pulse runs the blink timer while any icon shows a dot that blinks.
func (t *Tray) pulse() {
	blinking := false
	for i := range t.slots {
		if t.slots[i].view.Shown && len(t.frames(i)) > 1 {
			blinking = true
		}
	}
	if blinking == t.pulsing {
		return
	}
	t.pulsing = blinking
	if blinking {
		t.desk.SetTimer(t.hwnd, pulseTimer, pulseMs)
	} else {
		t.desk.KillTimer(t.hwnd, pulseTimer)
		t.frame = 0 // the next blink starts on its bright frame
	}
}

func (t *Tray) iconData(i int) win.NOTIFYICONDATAW {
	return win.NOTIFYICONDATAW{Hwnd: t.hwnd, UID: uint32(i + 1)}
}

// dotColor is the blink setting that applies to a state's dot, and false for
// Sleeping's gray, which never blinks.
func dotColor(s art.State) (setup.Color, bool) {
	switch s {
	case art.Done, art.Stopped:
		return setup.Green, true
	case art.Working:
		return setup.Yellow, true
	case art.Needs:
		return setup.Red, true
	}
	return 0, false
}

// frame is one of the pictures an icon takes turns showing: which of its dots
// are dim. An icon with one dot has no back one.
type frame struct {
	frontDim, backDim bool
}

// blinkFrames is the frames d takes turns showing: all bright, then with each
// dot whose color blinks dim. If none blinks, there's only the bright one.
func blinkFrames(d art.Dots, blink map[setup.Color]bool) []frame {
	blinks := func(s art.State) bool {
		c, ok := dotColor(s)
		return ok && blink[c]
	}
	bright := frame{}
	dim := frame{frontDim: blinks(d.Front), backDim: d.Two && blinks(d.Back)}
	if dim == bright {
		return []frame{bright}
	}
	return []frame{bright, dim}
}

// frames is the frames icon i takes turns showing.
func (t *Tray) frames(i int) []frame {
	return blinkFrames(t.slots[i].shown, t.blink)
}

// currentIcon is the picture icon i shows right now.
func (t *Tray) currentIcon(i int) windows.Handle {
	f := t.frames(i)
	now := f[t.frame%len(f)]
	return t.icons.Get(t.slots[i].shown, now.frontDim, now.backDim)
}

// addIcon puts icon i in the tray.
func (t *Tray) addIcon(i int) {
	sl := &t.slots[i]
	nid := t.iconData(i)
	nid.UFlags = win.NIF_MESSAGE | win.NIF_ICON | t.list.tipFlags()
	nid.UCallbackMessage = wmTray
	nid.HIcon = t.currentIcon(i)
	nid.SetTip(sl.tip)
	if err := t.desk.NotifyIcon(win.NIM_ADD, &nid); err != nil {
		// An add also fails if the icon is already there (Windows sends
		// TaskbarCreated for some display changes too); then updating it works.
		// That leaves its old name, whatever it was.
		sl.added, sl.name = t.updateIcon(i) == nil, ""
		return
	}
	// Version 4: clicks arrive as WM_CONTEXTMENU / NIN_SELECT in lParam's low
	// word, and the icon's ID in its high word.
	nid.UVersion = win.NOTIFYICON_V4
	t.desk.NotifyIcon(win.NIM_SETVERSION, &nid)
	sl.added, sl.pinTries = true, 0
	sl.name, sl.hidden = sl.tip, false
}

// needsRename reports whether icon i's name is out of date and can be put right
// now. Only screen readers use the names. Renaming takes the keyboard focus off
// the icon, so it waits until the user has left the taskbar; the next refresh
// asks again. An icon that's still hidden can't wait.
func (t *Tray) needsRename(i int) bool {
	sl := &t.slots[i]
	return sl.hidden || t.reader && sl.name != sl.tip && !t.desk.TaskbarFocused()
}

// renameIcon makes icon i's hover text its name too, and updates its picture.
// Windows names an icon after the text it was added with, and changing the text
// doesn't change that. Hiding the icon and showing it again does: Windows makes
// it a new button, in the same place, too fast to see.
func (t *Tray) renameIcon(i int) {
	sl := &t.slots[i]
	nid := t.iconData(i)
	nid.UFlags = win.NIF_STATE
	nid.DwState, nid.DwStateMask = win.NIS_HIDDEN, win.NIS_HIDDEN
	if t.desk.NotifyIcon(win.NIM_MODIFY, &nid) != nil {
		t.updateIcon(i) // the next refresh tries to rename it again
		return
	}
	nid.UFlags = win.NIF_STATE | win.NIF_ICON | t.list.tipFlags()
	nid.DwState = 0
	nid.HIcon = t.currentIcon(i)
	nid.SetTip(sl.tip)
	if t.desk.NotifyIcon(win.NIM_MODIFY, &nid) != nil {
		sl.hidden = true // the next refresh tries again
		return
	}
	sl.name, sl.hidden = sl.tip, false
}

// updateIcon sends icon i's current frame and hover text to the tray.
func (t *Tray) updateIcon(i int) error {
	nid := t.iconData(i)
	nid.UFlags = win.NIF_ICON | t.list.tipFlags()
	nid.HIcon = t.currentIcon(i)
	nid.SetTip(t.slots[i].tip)
	return t.desk.NotifyIcon(win.NIM_MODIFY, &nid)
}

// removeIcon takes icon i out of the tray.
func (t *Tray) removeIcon(i int) {
	nid := t.iconData(i)
	t.desk.NotifyIcon(win.NIM_DELETE, &nid)
	t.slots[i].added, t.slots[i].hidden = false, false
}

// removeIcons takes every icon out of the tray, as Blip closes.
func (t *Tray) removeIcons() {
	t.list.closeList()
	t.desk.KillTimer(t.hwnd, pulseTimer)
	t.pulsing = false
	for i := range t.slots {
		if t.slots[i].added {
			t.removeIcon(i)
		}
	}
}

// wndProc gets every message sent to the hidden window.
func wndProc(hwnd windows.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	if current == nil {
		return win.DefWindowProc(hwnd, msg, wParam, lParam)
	}
	return current.message(hwnd, msg, wParam, lParam)
}

// message handles a message sent to the hidden window.
func (t *Tray) message(hwnd windows.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	l := &t.list
	if t.crashed {
		// The crash message is open, and Windows still delivers messages here.
		// Closing Blip (by --quit, install or uninstall) must still work.
		switch msg {
		case win.WM_CLOSE:
			win.DestroyWindow(hwnd)
			return 0
		case win.WM_DESTROY:
			win.PostQuitMessage(0) // closes the crash message too
			return 0
		}
		return win.DefWindowProc(hwnd, msg, wParam, lParam)
	}
	// Explorer restarted, and its new tray doesn't have our icons.
	// (Registered message numbers aren't constants, so this can't be a case.)
	if t.taskbarCreated != 0 && msg == t.taskbarCreated {
		for i := range t.slots {
			t.slots[i].added = false
		}
		t.refresh()
		return 0
	}
	switch msg {
	case wmTray:
		// With version 4, lParam's low word says what happened and its high
		// word which icon.
		i := int(lParam>>16&0xFFFF) - 1
		switch uint32(lParam & 0xFFFF) {
		case win.NIN_SELECT: // left-click
			if !l.closedByClick(i) {
				t.leftClick(i)
			}
		case win.NIN_KEYSELECT: // Enter/Space
			t.leftClick(i)
		case win.WM_CONTEXTMENU: // right-click, or Shift+F10
			t.openMenu(i)
		case win.NIN_POPUPOPEN: // the mouse rests on the icon
			t.hoverList(i)
		case win.NIN_POPUPCLOSE:
			// The mouse may be on its way to the list: checkMouse closes that.
			if !l.focused && !l.byMouse {
				l.closeList()
			}
		}
		return 0
	case wmRefresh:
		t.take()
		t.refresh()
		return 0
	case win.WM_TIMER:
		if wParam == pulseTimer {
			t.frame++
			for i := range t.slots {
				if t.slots[i].added && len(t.frames(i)) > 1 {
					t.updateIcon(i)
				}
			}
		}
		return 0
	case win.WM_SETTINGCHANGE:
		// Windows broadcasts this for many settings, among them light or dark
		// and the display scaling.
		t.followTaskbar()
		return 0
	case win.WM_DISPLAYCHANGE:
		l.closeList() // its icon may be somewhere else now
		t.followTaskbar()
		return 0
	case win.WM_CLOSE:
		t.removeIcons()
		win.DestroyWindow(hwnd)
		return 0
	case win.WM_DESTROY:
		win.PostQuitMessage(0)
		return 0
	}
	return win.DefWindowProc(hwnd, msg, wParam, lParam)
}

// crashWait is how long Crash gives the tray's own thread to close Blip.
const crashWait = 3 * time.Second

// Crash closes Blip after a panic in a goroutine other than the tray's own, so
// the next hook event starts a fresh one rather than leaving dots that no longer
// change. It asks the window to close, which takes the icons out of the tray,
// and ends the program if that takes too long.
func Crash() {
	Quit()
	time.Sleep(crashWait)
	os.Exit(2)
}

// Abandon stops the tray after a panic on its own thread, before a message box
// shows the error. The box keeps delivering messages to Blip's windows, and
// handling them as usual could panic again and take the box down with it.
func (t *Tray) Abandon() {
	t.crashed = true
	t.list.open = false
	win.ShowWindow(t.list.hwnd, windows.SW_HIDE)
	for i := range t.slots {
		if t.slots[i].added {
			t.removeIcon(i)
		}
	}
}

// Quit asks a running blip-tray to close. It reports whether one was found.
func Quit() bool {
	hwnd := win.FindWindow(ClassName)
	if hwnd == 0 {
		return false
	}
	return win.PostMessage(hwnd, win.WM_CLOSE, 0, 0) == nil
}
