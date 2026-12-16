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
	pulseTimer = 1              // timer ID for the working dot's pulse
	pulseMs    = 500            // time per pulse frame
	menuFlags  = win.TPM_RETURNCMD | win.TPM_NONOTIFY | win.TPM_RIGHTBUTTON | win.TPM_BOTTOMALIGN
)

// Menu item IDs.
const (
	menuExit       = 1
	menuStateFirst = 100 // menuStateFirst + int(state) picks a state (testing only)
)

// state is the running tray. Windows calls wndProc as a plain function with no
// way to pass a Go value, so the one tray lives in a package variable. Only the
// tray's own thread touches it.
var state struct {
	hwnd  windows.HWND
	icons *art.Icons
	tip   string
	shown art.State
	frame int // which of the state's frames is showing
}

// Run shows Blip in the tray in the given state, and blocks until the user
// picks Exit or the window is closed (e.g. by `blip-tray --quit`).
func Run(icons *art.Icons, initial art.State) error {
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
	// to re-add the icon after Explorer restarts. TODO025.)
	hwnd, err := win.CreateWindowEx(0, className, windows.StringToUTF16Ptr("Blip"), 0,
		0, 0, 0, 0, 0, 0, inst)
	if err != nil {
		return err
	}
	state.hwnd, state.icons, state.shown = hwnd, icons, initial
	state.tip = tipFor(initial)

	if err := addIcon(); err != nil {
		win.DestroyWindow(hwnd)
		return err
	}
	show(initial)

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

// tipFor is the hover text for a state.
//
// TODO024: one line per session with its title and state.
// TODO046: final wording for each state.
func tipFor(s art.State) string {
	return "Blip: " + s.String()
}

// show switches the tray icon to state s, starting or stopping the pulse.
func show(s art.State) {
	state.shown, state.frame = s, 0
	state.tip = tipFor(s)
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

// updateIcon sends the current frame and hover text to the tray.
func updateIcon() {
	nid := iconData()
	nid.UFlags = win.NIF_ICON | win.NIF_TIP | win.NIF_SHOWTIP
	nid.HIcon = currentIcon()
	nid.SetTip(state.tip)
	win.ShellNotifyIcon(win.NIM_MODIFY, &nid)
}

func removeIcon() {
	win.KillTimer(state.hwnd, pulseTimer)
	nid := iconData()
	win.ShellNotifyIcon(win.NIM_DELETE, &nid)
}

// wndProc handles every message sent to the hidden window.
func wndProc(hwnd windows.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmTray:
		if uint32(lParam&0xFFFF) == win.WM_CONTEXTMENU {
			showMenu(hwnd)
		}
		return 0
	case win.WM_TIMER:
		if wParam == pulseTimer {
			state.frame++
			updateIcon()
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
// Start with Windows), replacing the "Show state" test submenu.
func showMenu(hwnd windows.HWND) {
	menu, err := win.CreatePopupMenu()
	if err != nil {
		return
	}
	defer win.DestroyMenu(menu) // also destroys the submenu

	// Testing aid until real sessions drive the icon (TODO024).
	states, err := win.CreatePopupMenu()
	if err != nil {
		return
	}
	for _, s := range art.States {
		flags := uint32(win.MF_STRING)
		if s == state.shown {
			flags |= win.MF_CHECKED
		}
		win.AppendMenu(states, flags, uintptr(menuStateFirst+int(s)), s.String())
	}
	win.AppendMenu(menu, win.MF_POPUP, uintptr(states), "Show state (test)")
	win.AppendMenu(menu, win.MF_SEPARATOR, 0, "")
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

	switch {
	case cmd == menuExit:
		win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
	case cmd >= menuStateFirst && cmd < menuStateFirst+uint32(len(art.States)):
		show(art.State(cmd - menuStateFirst))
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
