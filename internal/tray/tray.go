// Package tray runs Blip's tray icon: a hidden window, its message loop, the
// icon itself and its menu.
package tray

import (
	"fmt"
	"runtime"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/art"
	"github.com/RyanDBurke/blip/internal/win"
)

// ClassName is the hidden window's class. `blip-tray --quit` finds the running
// copy by it.
const ClassName = "BlipTrayWindow"

const (
	iconID     = 1              // our only tray icon
	wmTray     = win.WM_APP + 1 // message Windows sends us for tray icon events
	wmRefresh  = win.WM_APP + 2 // posted by the watcher: sessions may have changed
	pulseTimer = 1              // timer ID for the working dot's pulse
	retryTimer = 2              // timer ID for retrying a failed icon add
	retryMs    = 2000           // time between retries
	pulseMs    = 500            // time per pulse frame
	menuFlags  = win.TPM_RETURNCMD | win.TPM_NONOTIFY | win.TPM_RIGHTBUTTON | win.TPM_BOTTOMALIGN
)

// Menu item IDs.
const (
	menuExit = 1
)

// Source says what the tray should show. Current is called on the tray's own
// thread; Watch runs on its own goroutine and calls changed whenever Current
// may give a new answer.
type Source interface {
	Current() (art.State, string)
	Watch(changed func())
}

// state is the running tray. Windows calls wndProc as a plain function with no
// way to pass a Go value, so the one tray lives in a package variable. Only the
// tray's own thread touches it.
var state struct {
	hwnd  windows.HWND
	icons *art.Icons
	src   Source
	tip   string
	shown art.State
	frame int // which of the state's frames is showing

	// taskbarCreated is the message Explorer broadcasts when it starts, e.g.
	// after a crash or restart. Its tray starts empty, so we add the icon again.
	taskbarCreated uint32
}

// Run shows Blip in the tray, keeps it in step with src, and blocks until the
// user picks Exit or the window is closed (e.g. by `blip-tray --quit`).
func Run(icons *art.Icons, src Source) error {
	// Windows ties a window to the OS thread that created it, and only that
	// thread receives its messages. Go moves goroutines between threads, so
	// pin this goroutine to its thread for the life of the window.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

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
	// to re-add the icon after Explorer restarts.)
	hwnd, err := win.CreateWindowEx(0, className, windows.StringToUTF16Ptr("Blip"), 0,
		0, 0, 0, 0, 0, 0, inst)
	if err != nil {
		return err
	}
	state.hwnd, state.icons, state.src = hwnd, icons, src
	state.shown, state.tip = src.Current()

	// If this fails, Blip still works; it just won't come back by itself after
	// Explorer restarts.
	state.taskbarCreated, _ = win.RegisterWindowMessage("TaskbarCreated")

	show(state.shown, state.tip)
	addIconOrRetry()

	// The watcher runs on another thread, so it can't touch the tray itself:
	// it posts a message, and this thread does the work in wndProc.
	go src.Watch(func() { win.PostMessage(hwnd, wmRefresh, 0, 0) })

	// The message loop: wait for a message, hand it to wndProc, repeat until
	// PostQuitMessage.
	var msg win.MSG
	for {
		ok, err := win.GetMessage(&msg)
		if err != nil {
			removeIcon()
			return err
		}
		if !ok {
			return nil
		}
		win.TranslateMessage(&msg)
		win.DispatchMessage(&msg)
	}
}

// refresh asks the source again and updates the icon if anything changed.
func refresh() {
	s, tip := state.src.Current()
	if s == state.shown && tip == state.tip {
		return
	}
	if s == state.shown {
		state.tip = tip
		updateIcon() // same state: keep the pulse where it is
		return
	}
	show(s, tip)
}

// show switches the tray icon to state s, starting or stopping the pulse.
func show(s art.State, tip string) {
	state.shown, state.frame, state.tip = s, 0, tip
	updateIcon()
	if len(state.icons.Frames(s)) > 1 {
		win.SetTimer(state.hwnd, pulseTimer, pulseMs)
	} else {
		win.KillTimer(state.hwnd, pulseTimer)
	}
}

func iconData() win.NOTIFYICONDATAW {
	return win.NOTIFYICONDATAW{Hwnd: state.hwnd, UID: iconID}
}

func currentIcon() windows.Handle {
	frames := state.icons.Frames(state.shown)
	return frames[state.frame%len(frames)]
}

func addIcon() error {
	nid := iconData()
	nid.UFlags = win.NIF_MESSAGE | win.NIF_ICON | win.NIF_TIP | win.NIF_SHOWTIP
	nid.UCallbackMessage = wmTray
	nid.HIcon = currentIcon()
	nid.SetTip(state.tip)
	if err := win.ShellNotifyIcon(win.NIM_ADD, &nid); err != nil {
		return err
	}
	// Version 4: clicks arrive as WM_CONTEXTMENU / NIN_SELECT in lParam's low word.
	nid.UVersion = win.NOTIFYICON_V4
	return win.ShellNotifyIcon(win.NIM_SETVERSION, &nid)
}

// addIconOrRetry adds the icon to the tray, or if that fails (say, Blip
// started at login before the taskbar was ready), tries again every couple of
// seconds until it works.
func addIconOrRetry() {
	// An add also fails if the icon is already there (Windows sends
	// TaskbarCreated for some display changes too); then updating it works.
	if addIcon() == nil || updateIcon() == nil {
		win.KillTimer(state.hwnd, retryTimer)
		return
	}
	win.SetTimer(state.hwnd, retryTimer, retryMs)
}

// updateIcon sends the current frame and hover text to the tray.
func updateIcon() error {
	nid := iconData()
	nid.UFlags = win.NIF_ICON | win.NIF_TIP | win.NIF_SHOWTIP
	nid.HIcon = currentIcon()
	nid.SetTip(state.tip)
	return win.ShellNotifyIcon(win.NIM_MODIFY, &nid)
}

func removeIcon() {
	win.KillTimer(state.hwnd, pulseTimer)
	win.KillTimer(state.hwnd, retryTimer)
	nid := iconData()
	win.ShellNotifyIcon(win.NIM_DELETE, &nid)
}

// wndProc handles every message sent to the hidden window.
func wndProc(hwnd windows.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	// Explorer restarted, and its new tray doesn't have our icon.
	// (Registered message numbers aren't constants, so this can't be a case.)
	if state.taskbarCreated != 0 && msg == state.taskbarCreated {
		addIconOrRetry()
		return 0
	}
	switch msg {
	case wmTray:
		if uint32(lParam&0xFFFF) == win.WM_CONTEXTMENU {
			showMenu(hwnd)
		}
		return 0
	case wmRefresh:
		refresh()
		return 0
	case win.WM_TIMER:
		switch wParam {
		case pulseTimer:
			state.frame++
			updateIcon()
		case retryTimer:
			addIconOrRetry()
		}
		return 0
	case win.WM_CLOSE:
		removeIcon()
		win.DestroyWindow(hwnd)
		return 0
	case win.WM_DESTROY:
		win.PostQuitMessage(0)
		return 0
	}
	return win.DefWindowProc(hwnd, msg, wParam, lParam)
}

// showMenu shows the right-click menu at the mouse pointer.
//
// TODO026: the full menu (sessions, Clear finished, Open icons folder,
// Start with Windows).
func showMenu(hwnd windows.HWND) {
	menu, err := win.CreatePopupMenu()
	if err != nil {
		return
	}
	defer win.DestroyMenu(menu)
	win.AppendMenu(menu, win.MF_STRING, menuExit, "Exit")

	pt, err := win.GetCursorPos()
	if err != nil {
		return
	}

	// Windows quirk: the menu only closes when you click elsewhere if our
	// window is in the foreground first, and it needs a message afterwards.
	win.SetForegroundWindow(hwnd)
	cmd := win.TrackPopupMenu(menu, menuFlags, pt.X, pt.Y, hwnd)
	win.PostMessage(hwnd, win.WM_NULL, 0, 0)

	if cmd == menuExit {
		win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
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
