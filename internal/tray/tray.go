// Package tray runs Blip's tray icons: a hidden window, its message loop, the
// icons themselves (one per session, or one for all of them), their clicks
// and the menu.
package tray

import (
	"fmt"
	"os"
	"runtime"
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
	wmRefresh  = win.WM_APP + 2 // posted by the watcher: sessions may have changed
	pulseTimer = 1              // timer ID for the blinking dots
	pinTries   = 60             // refreshes (about a second apart) to wait for Windows to record an icon
	pulseMs    = 500            // time per pulse frame
)

// Source is where the tray gets its sessions. Entries is called on the
// tray's own thread; Watch runs on its own goroutine and calls changed whenever
// Entries may give a new answer, and at least once a second.
type Source interface {
	Entries() []overview.Entry // every session, most urgent first
	Watch(changed func())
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
	pinned   bool          // PinOnce has settled
	pinTries int
}

// Issue #54: shared package state, wired straight to the registry and Windows

// state is the running tray. Windows calls wndProc as a plain function with no
// way to pass a Go value, so the one tray lives in a package variable. Only the
// tray's own thread touches it.
var state struct {
	hwnd       windows.HWND
	icons      *art.Icons
	src        Source
	lightBar   bool                 // icons are drawn for a light taskbar
	dpi        int                  // and for this display scaling: 96 is 100%
	perSession bool                 // an icon per session, not one for all
	blink      map[setup.Color]bool // which dot colors blink
	zoom       int                  // the zoom the user picked, in percent
	slots      [maxIcons]slot
	frame      int  // which frame blinking dots show; shared, so they blink together
	pulsing    bool // the pulse timer is running

	// taskbarCreated is the message Explorer broadcasts when it starts, e.g.
	// after a crash or restart. Its tray starts empty, so we add the icons again.
	taskbarCreated uint32

	exe string // this program, for Start with Windows and pinning

	crashed bool // Abandon was called: only closing still works
}

// makeIcons builds the icons for the taskbar's color and scaling.
func makeIcons() (*art.Icons, error) {
	return art.NewIcons(win.SmallIconSize(state.dpi), state.lightBar)
}

// Run shows Blip in the tray, keeps him in step with src, and blocks until the
// user picks Exit or the window is closed (e.g. by `blip-tray --quit`).
func Run(src Source) error {
	// Windows ties a window to the OS thread that created it, and only that
	// thread receives its messages. Go moves goroutines between threads, so
	// pin this goroutine to its thread for the life of the window.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	state.lightBar, state.dpi = setup.LightTaskbar(), screenDPI()
	icons, err := makeIcons()
	if err != nil {
		return err
	}
	state.icons = icons
	defer func() { state.icons.Destroy() }()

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

	// A hidden top-level window, never shown. (A message-only window would be
	// lighter, but it can't receive the TaskbarCreated broadcast that tells us
	// to re-add the icons after Explorer restarts.)
	hwnd, err := win.CreateWindowEx(0, className, windows.StringToUTF16Ptr("Blip"), 0,
		0, 0, 0, 0, 0, 0, inst)
	if err != nil {
		return err
	}
	state.hwnd, state.src = hwnd, src
	state.exe, _ = os.Executable()
	state.perSession = setup.IconPerSession()
	state.zoom = setup.Zoom()
	state.blink = map[setup.Color]bool{}
	for _, c := range setup.Colors {
		state.blink[c] = setup.Blinks(c)
	}

	// If this fails, Blip still works; he just won't come back by himself
	// after Explorer restarts.
	state.taskbarCreated, _ = win.RegisterWindowMessage("TaskbarCreated")

	makeList(inst)

	// Adds the icons. If that fails (say, Blip started at sign-in before the
	// taskbar was ready), each later refresh tries again.
	refresh()

	// The watcher runs on another thread, so it can't touch the tray itself:
	// it posts a message, and this thread does the work in wndProc.
	// Issue #54: reads files on the thread that runs the menus, for every change
	go func() {
		defer logfile.Recover(Crash)
		src.Watch(func() { win.PostMessage(hwnd, wmRefresh, 0, 0) })
	}()

	// The message loop: wait for a message, hand it to wndProc, repeat until
	// PostQuitMessage.
	var msg win.MSG
	for {
		ok, err := win.GetMessage(&msg)
		if err != nil {
			removeIcons()
			return err
		}
		if !ok {
			return nil
		}
		win.TranslateMessage(&msg)
		win.DispatchMessage(&msg)
	}
}

// refresh asks the source again and brings every icon up to date: which
// sessions each one shows, and whether it's in the tray at all. It runs at least
// once a second, so it also catches a change to the taskbar that no message
// told us about.
func refresh() {
	followTaskbar()
	n := 1
	if state.perSession {
		n = maxIcons
	}
	// Issue #54: reads files on the thread that runs the menus, for every change
	entries := state.src.Entries()
	views := overview.Layout(entries, n)
	for i := range state.slots {
		var v overview.Icon // an icon past n isn't shown
		if i < len(views) {
			v = views[i]
		}
		setSlot(i, v)
	}
	pulse()
	pinOnce()
	refreshList(entries)
}

// setSlot makes icon i show v, changing the tray only if something changed.
func setSlot(i int, v overview.Icon) {
	sl := &state.slots[i]
	dots, tip := v.Dots(), overview.Tip(v.Entries)
	changed := dots != sl.shown || tip != sl.tip
	sl.view, sl.shown, sl.tip = v, dots, tip
	switch {
	case !v.Shown:
		if sl.added {
			removeIcon(i)
		}
	case !sl.added:
		addIcon(i) // if it fails, the next refresh tries again
	case changed:
		updateIcon(i)
	}
}

// pulse runs the blink timer while any icon shows a dot that blinks.
func pulse() {
	blinking := false
	for i := range state.slots {
		if state.slots[i].view.Shown && len(frames(i)) > 1 {
			blinking = true
		}
	}
	if blinking == state.pulsing {
		return
	}
	state.pulsing = blinking
	if blinking {
		win.SetTimer(state.hwnd, pulseTimer, pulseMs)
	} else {
		win.KillTimer(state.hwnd, pulseTimer)
		state.frame = 0 // the next blink starts on its bright frame
	}
}

func iconData(i int) win.NOTIFYICONDATAW {
	return win.NOTIFYICONDATAW{Hwnd: state.hwnd, UID: uint32(i + 1)}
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
func frames(i int) []frame {
	return blinkFrames(state.slots[i].shown, state.blink)
}

// currentIcon is the picture icon i shows right now.
func currentIcon(i int) windows.Handle {
	f := frames(i)
	now := f[state.frame%len(f)]
	return state.icons.Get(state.slots[i].shown, now.frontDim, now.backDim)
}

// addIcon puts icon i in the tray.
func addIcon(i int) {
	sl := &state.slots[i]
	nid := iconData(i)
	nid.UFlags = win.NIF_MESSAGE | win.NIF_ICON | tipFlags()
	nid.UCallbackMessage = wmTray
	nid.HIcon = currentIcon(i)
	nid.SetTip(sl.tip)
	if err := win.ShellNotifyIcon(win.NIM_ADD, &nid); err != nil {
		// An add also fails if the icon is already there (Windows sends
		// TaskbarCreated for some display changes too); then updating it works.
		sl.added = updateIcon(i) == nil
		return
	}
	// Version 4: clicks arrive as WM_CONTEXTMENU / NIN_SELECT in lParam's low
	// word, and the icon's ID in its high word.
	nid.UVersion = win.NOTIFYICON_V4
	win.ShellNotifyIcon(win.NIM_SETVERSION, &nid)
	sl.added, sl.pinTries = true, 0
}

// updateIcon sends icon i's current frame and hover text to the tray.
func updateIcon(i int) error {
	nid := iconData(i)
	nid.UFlags = win.NIF_ICON | tipFlags()
	nid.HIcon = currentIcon(i)
	nid.SetTip(state.slots[i].tip)
	return win.ShellNotifyIcon(win.NIM_MODIFY, &nid)
}

// removeIcon takes icon i out of the tray.
func removeIcon(i int) {
	nid := iconData(i)
	win.ShellNotifyIcon(win.NIM_DELETE, &nid)
	state.slots[i].added = false
}

// removeIcons takes every icon out of the tray, as Blip closes.
func removeIcons() {
	closeList()
	win.KillTimer(state.hwnd, pulseTimer)
	state.pulsing = false
	for i := range state.slots {
		if state.slots[i].added {
			removeIcon(i)
		}
	}
}

// wndProc handles every message sent to the hidden window.
func wndProc(hwnd windows.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	if state.crashed {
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
	if state.taskbarCreated != 0 && msg == state.taskbarCreated {
		for i := range state.slots {
			state.slots[i].added = false
		}
		refresh()
		return 0
	}
	switch msg {
	case wmTray:
		// With version 4, lParam's low word says what happened and its high
		// word which icon.
		i := int(lParam>>16&0xFFFF) - 1
		switch uint32(lParam & 0xFFFF) {
		case win.NIN_SELECT: // left-click
			if !closedByClick(i) {
				leftClick(i)
			}
		case win.NIN_KEYSELECT: // Enter/Space
			leftClick(i)
		case win.WM_CONTEXTMENU: // right-click, or Shift+F10
			openMenu(i)
		case win.NIN_POPUPOPEN: // the mouse rests on the icon
			hoverList(i)
		case win.NIN_POPUPCLOSE:
			// The mouse may be on its way to the list: checkMouse closes that.
			if !list.focused && !list.byMouse {
				closeList()
			}
		}
		return 0
	case wmRefresh:
		refresh()
		return 0
	case win.WM_TIMER:
		if wParam == pulseTimer {
			state.frame++
			for i := range state.slots {
				if state.slots[i].added && len(frames(i)) > 1 {
					updateIcon(i)
				}
			}
		}
		return 0
	case win.WM_SETTINGCHANGE:
		// Windows broadcasts this for many settings, among them light or dark
		// and the display scaling.
		followTaskbar()
		return 0
	case win.WM_DISPLAYCHANGE:
		closeList() // its icon may be somewhere else now
		followTaskbar()
		return 0
	case win.WM_CLOSE:
		removeIcons()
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
func Abandon() {
	state.crashed = true
	list.open = false
	win.ShowWindow(list.hwnd, windows.SW_HIDE)
	for i := range state.slots {
		if state.slots[i].added {
			removeIcon(i)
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
