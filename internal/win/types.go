// Package win declares the Windows API functions, structs and constants that
// golang.org/x/sys/windows doesn't provide.
//
// Every raw call into a Windows DLL stays inside this package. Callers get
// small typed Go functions that return a Go error instead.
package win

import (
	"strings"

	"golang.org/x/sys/windows"
)

// Issue #60: has unused parts

// Window messages.
const (
	WM_NULL    = 0x0000
	WM_DESTROY = 0x0002
	WM_PAINT   = 0x000F
	WM_CLOSE   = 0x0010
	// WM_SETTINGCHANGE is broadcast when a Windows setting changes.
	WM_SETTINGCHANGE = 0x001A
	WM_ERASEBKGND    = 0x0014
	WM_CONTEXTMENU   = 0x007B
	WM_COMMAND       = 0x0111
	WM_TIMER         = 0x0113
	WM_APP           = 0x8000

	// What the session list handles.
	WM_ACTIVATE      = 0x0006
	WM_MOUSEACTIVATE = 0x0021
	WM_DRAWITEM      = 0x002B
	WM_KEYDOWN       = 0x0100
	WM_MOUSEMOVE     = 0x0200
	WM_LBUTTONDOWN   = 0x0201
	WM_LBUTTONUP     = 0x0202
	WM_LBUTTONDBLCLK = 0x0203
	WM_MOUSELEAVE    = 0x02A3

	WA_INACTIVE   = 0 // WM_ACTIVATE: another window is active now
	MA_NOACTIVATE = 3 // answers WM_MOUSEACTIVATE: take the click, not the focus
	VK_RETURN     = 0x0D
	VK_ESCAPE     = 0x1B
	KF_REPEAT     = 1 << 30 // WM_KEYDOWN's lParam: the key was already down
)

// Shell_NotifyIcon messages and flags.
const (
	NIM_ADD        = 0x0
	NIM_MODIFY     = 0x1
	NIM_DELETE     = 0x2
	NIM_SETVERSION = 0x4

	NIF_MESSAGE   = 0x01
	NIF_ICON      = 0x02
	NIF_TIP       = 0x04
	NIF_SHOWTIP   = 0x80
	NOTIFYICON_V4 = 4 // NOTIFYICON_VERSION_4

	// NIN_SELECT is sent (in the low word of lParam) when the icon is left-clicked.
	NIN_SELECT = 0x0400
	// NIN_KEYSELECT is sent when the icon is chosen with the keyboard.
	NIN_KEYSELECT = 0x0401
	// NIN_POPUPOPEN and NIN_POPUPCLOSE say when to show and hide the icon's own
	// popup. They're sent only if the icon doesn't ask for the standard hover
	// text (NIF_SHOWTIP).
	NIN_POPUPOPEN  = 0x0406
	NIN_POPUPCLOSE = 0x0407
)

// Menu flags.
const (
	MF_STRING       = 0x0000
	MF_GRAYED       = 0x0001
	MF_CHECKED      = 0x0008
	MF_POPUP        = 0x0010
	MF_SEPARATOR    = 0x0800
	TPM_RIGHTBUTTON = 0x0002
	TPM_BOTTOMALIGN = 0x0020
	TPM_NONOTIFY    = 0x0080
	TPM_RETURNCMD   = 0x0100
)

// System metrics and DPI.
const (
	SM_CXSMICON = 49

	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 is the handle value -4.
	DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = ^uintptr(3)
)

// GDI constants.
const (
	BI_RGB         = 0
	DIB_RGB_COLORS = 0
)

// POINT is a screen position in pixels.
type POINT struct {
	X, Y int32
}

// MSG is a message from a thread's message queue.
type MSG struct {
	Hwnd     windows.HWND
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       POINT
	LPrivate uint32
}

// WNDCLASSEXW describes a window class for RegisterClassEx.
type WNDCLASSEXW struct {
	CbSize     uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   windows.Handle
	Icon       windows.Handle
	Cursor     windows.Handle
	Background windows.Handle
	MenuName   *uint16
	ClassName  *uint16
	IconSm     windows.Handle
}

// NOTIFYICONDATAW describes a tray icon for Shell_NotifyIcon.
// Go lays out struct fields with the same padding as C, so this matches the
// Windows header on both x64 and ARM64 (checked in types_test.go).
type NOTIFYICONDATAW struct {
	CbSize           uint32
	Hwnd             windows.HWND
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            windows.Handle
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32 // a union with uTimeout in C
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         windows.GUID
	HBalloonIcon     windows.Handle
}

// SetTip copies s into SzTip, cut to fit (Windows allows 127 characters).
// Zero characters, which would end the text early, become spaces.
func (n *NOTIFYICONDATAW) SetTip(s string) {
	// StringToUTF16 panics on a zero character. It adds the trailing one itself.
	u := windows.StringToUTF16(strings.ReplaceAll(s, "\x00", " "))
	if len(u) > len(n.SzTip) {
		u = u[:len(n.SzTip)]
		u[len(u)-1] = 0
	}
	n.SzTip = [128]uint16{}
	copy(n.SzTip[:], u)
}

// BITMAPINFOHEADER describes a device-independent bitmap.
type BITMAPINFOHEADER struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

// ICONINFO describes an icon for CreateIconIndirect.
type ICONINFO struct {
	FIcon    int32 // 1 = icon, 0 = cursor
	XHotspot uint32
	YHotspot uint32
	HbmMask  windows.Handle
	HbmColor windows.Handle
}

// MIIM_BITMAP says a MENUITEMINFOW sets HbmpItem.
const MIIM_BITMAP = 0x0080

// MENUITEMINFOW describes a menu item for SetMenuItemInfoW.
type MENUITEMINFOW struct {
	CbSize        uint32
	FMask         uint32
	FType         uint32
	FState        uint32
	WID           uint32
	HSubMenu      windows.Handle
	HbmpChecked   windows.Handle
	HbmpUnchecked windows.Handle
	DwItemData    uintptr
	DwTypeData    *uint16
	Cch           uint32
	HbmpItem      windows.Handle
}
