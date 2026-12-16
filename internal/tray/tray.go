// Package tray runs Blip's tray icon: a hidden window, its message loop, the
// icon itself and its menu.
package tray

import (
	"fmt"
	"runtime"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/win"
)

// ClassName is the hidden window's class. `blip-tray --quit` finds the running
// copy by it.
const ClassName = "BlipTrayWindow"

const (
	iconID    = 1              // our only tray icon
	wmTray    = win.WM_APP + 1 // message Windows sends us for tray icon events
	menuExit  = 1              // menu item IDs
	menuFlags = win.TPM_RETURNCMD | win.TPM_NONOTIFY | win.TPM_RIGHTBUTTON | win.TPM_BOTTOMALIGN
)

// state is the running tray. Windows calls wndProc as a plain function with no
// way to pass a Go value, so the one tray lives in a package variable.
var state struct {
	hwnd windows.HWND
	icon windows.Handle
	tip  string
}

// Run shows icon in the tray with the given hover text, and blocks until the
// user picks Exit or the window is closed (e.g. by `blip-tray --quit`).
func Run(icon windows.Handle, tip string) error {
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
	state.hwnd, state.icon, state.tip = hwnd, icon, tip

	if err := addIcon(); err != nil {
		win.DestroyWindow(hwnd)
		return err
	}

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

func iconData() win.NOTIFYICONDATAW {
	return win.NOTIFYICONDATAW{Hwnd: state.hwnd, UID: iconID}
}

func addIcon() error {
	nid := iconData()
	nid.UFlags = win.NIF_MESSAGE | win.NIF_ICON | win.NIF_TIP | win.NIF_SHOWTIP
	nid.UCallbackMessage = wmTray
	nid.HIcon = state.icon
	nid.SetTip(state.tip)
	if err := win.ShellNotifyIcon(win.NIM_ADD, &nid); err != nil {
		return err
	}
	// Version 4: clicks arrive as WM_CONTEXTMENU / NIN_SELECT in lParam's low word.
	nid.UVersion = win.NOTIFYICON_V4
	return win.ShellNotifyIcon(win.NIM_SETVERSION, &nid)
}

func removeIcon() {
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
	if err := win.AppendMenu(menu, win.MF_STRING, menuExit, "Exit"); err != nil {
		return
	}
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
