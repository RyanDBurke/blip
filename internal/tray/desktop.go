package tray

import (
	"image/color"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/prefs"
	"github.com/RyanDBurke/blip/internal/win"
)

// What the tray asks of Windows and of the user's settings, behind interfaces.
// The tests use fakes, so they never touch the real taskbar, focus or settings.

// desktop is the taskbar, the screen and the focus.
type desktop interface {
	// NotifyIcon adds, changes or removes a tray icon (win.NIM_ADD etc.).
	NotifyIcon(message uint32, nid *win.NOTIFYICONDATAW) error
	// IconRect is where tray icon id is, and WorkArea its screen, less the taskbar.
	IconRect(hwnd windows.HWND, id uint32) (windows.Rect, error)
	WorkArea(icon windows.Rect) (windows.Rect, error)
	ScreenDPI() (int, error)

	// ScreenReader reports whether a screen reader is running, and
	// TaskbarFocused whether the taskbar has the keyboard.
	ScreenReader() bool
	TaskbarFocused() bool

	SetTimer(hwnd windows.HWND, id uintptr, ms uint32)
	KillTimer(hwnd windows.HWND, id uintptr)
	PostMessage(hwnd windows.HWND, msg uint32, wParam, lParam uintptr) error

	// TakeForeground brings a window of Blip's to the front, and reports whether
	// Windows allowed it. SetFocus gives a control in it the keyboard.
	TakeForeground(hwnd windows.HWND) bool
	SetFocus(hwnd windows.HWND)

	// PickFromMenu shows a plain Windows menu at the mouse pointer and waits. It
	// returns the chosen item's id, or 0 if there's none.
	PickFromMenu(hwnd windows.HWND, items []menuItem) int
}

// menuItem is an item of a plain Windows menu, or a line if it has no text.
type menuItem struct {
	id   int
	text string
	gray bool
}

// preferences is Blip's settings, and the ones of Windows that it follows.
type preferences interface {
	IconPerSession() bool
	SetIconPerSession(on bool) error
	Blinks(c prefs.Color) bool
	SetBlinks(c prefs.Color, on bool) error
	Zoom() int
	SetZoom(percent int) error
	StartsWithWindows(exe string) bool
	SetStartWithWindows(exe string, on bool) error
	PinOnce(exe string, uid uint32) bool

	LightTaskbar() bool
	LightApps() bool
	Accent(light bool) color.NRGBA
}

// realDesktop is the desktop the user sees.
type realDesktop struct{}

func (realDesktop) NotifyIcon(message uint32, nid *win.NOTIFYICONDATAW) error {
	return win.ShellNotifyIcon(message, nid)
}

func (realDesktop) IconRect(hwnd windows.HWND, id uint32) (windows.Rect, error) {
	return win.NotifyIconRect(hwnd, id)
}

func (realDesktop) WorkArea(icon windows.Rect) (windows.Rect, error) { return win.WorkArea(icon) }

func (realDesktop) ScreenDPI() (int, error) { return win.ScreenDPI() }

func (realDesktop) ScreenReader() bool { return win.ScreenReader() }

func (realDesktop) TaskbarFocused() bool {
	switch win.ClassName(windows.GetForegroundWindow()) {
	case "Shell_TrayWnd", // the taskbar
		"TopLevelWindowForOverflowXamlIsland": // the icons behind its ^
		return true
	}
	return false
}

func (realDesktop) SetTimer(hwnd windows.HWND, id uintptr, ms uint32) { win.SetTimer(hwnd, id, ms) }

func (realDesktop) KillTimer(hwnd windows.HWND, id uintptr) { win.KillTimer(hwnd, id) }

func (realDesktop) PostMessage(hwnd windows.HWND, msg uint32, wParam, lParam uintptr) error {
	return win.PostMessage(hwnd, msg, wParam, lParam)
}

func (realDesktop) TakeForeground(hwnd windows.HWND) bool {
	win.SetForegroundWindow(hwnd)
	return windows.GetForegroundWindow() == hwnd
}

func (realDesktop) SetFocus(hwnd windows.HWND) { win.SetFocus(hwnd) }

func (realDesktop) PickFromMenu(hwnd windows.HWND, items []menuItem) int {
	menu, err := win.CreatePopupMenu()
	if err != nil {
		return 0
	}
	defer win.DestroyMenu(menu)
	for _, it := range items {
		flags := uint32(win.MF_STRING)
		if it.text == "" {
			flags = win.MF_SEPARATOR
		}
		if it.gray {
			flags |= win.MF_GRAYED
		}
		win.AppendMenu(menu, flags, uintptr(it.id), it.text)
	}

	pt, err := win.GetCursorPos()
	if err != nil {
		return 0
	}
	// Windows quirk: the menu only closes when you click elsewhere if our
	// window is in the foreground first, and it needs a message afterward.
	win.SetForegroundWindow(hwnd)
	chosen := win.TrackPopupMenu(menu, win.TPM_RETURNCMD|win.TPM_NONOTIFY|win.TPM_RIGHTBUTTON|win.TPM_BOTTOMALIGN,
		pt.X, pt.Y, hwnd)
	win.PostMessage(hwnd, win.WM_NULL, 0, 0)
	return int(chosen)
}

// realPreferences is the user's settings, in the registry.
type realPreferences struct{}

func (realPreferences) IconPerSession() bool                   { return prefs.IconPerSession() }
func (realPreferences) SetIconPerSession(on bool) error        { return prefs.SetIconPerSession(on) }
func (realPreferences) Blinks(c prefs.Color) bool              { return prefs.Blinks(c) }
func (realPreferences) SetBlinks(c prefs.Color, on bool) error { return prefs.SetBlinks(c, on) }
func (realPreferences) Zoom() int                              { return prefs.Zoom() }
func (realPreferences) SetZoom(percent int) error              { return prefs.SetZoom(percent) }
func (realPreferences) StartsWithWindows(exe string) bool      { return prefs.StartsWithWindows(exe) }
func (realPreferences) SetStartWithWindows(exe string, on bool) error {
	return prefs.SetStartWithWindows(exe, on)
}
func (realPreferences) PinOnce(exe string, uid uint32) bool { return prefs.PinOnce(exe, uid) }
func (realPreferences) LightTaskbar() bool                  { return prefs.LightTaskbar() }
func (realPreferences) LightApps() bool                     { return prefs.LightApps() }
func (realPreferences) Accent(light bool) color.NRGBA       { return prefs.Accent(light) }
