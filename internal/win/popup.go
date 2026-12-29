package win

import (
	"fmt"
	"image/color"
	"math"
	"unsafe"

	"golang.org/x/sys/windows"
)

// What the session list's window, which is also the menu's, needs: a small
// window on top of the others, and drawing text, boxes and icons in it.

var (
	procShellNotifyIconGetRect     = shell32.NewProc("Shell_NotifyIconGetRect")
	procSystemParametersInfoForDpi = user32.NewProc("SystemParametersInfoForDpi")
	procMonitorFromRect            = user32.NewProc("MonitorFromRect")
	procGetMonitorInfoW            = user32.NewProc("GetMonitorInfoW")
	procGetDpiForMonitor           = shcore.NewProc("GetDpiForMonitor")
	procSetWindowPos               = user32.NewProc("SetWindowPos")
	procInvalidateRect             = user32.NewProc("InvalidateRect")
	procBeginPaint                 = user32.NewProc("BeginPaint")
	procEndPaint                   = user32.NewProc("EndPaint")
	procGetDC                      = user32.NewProc("GetDC")
	procReleaseDC                  = user32.NewProc("ReleaseDC")
	procFillRect                   = user32.NewProc("FillRect")
	procDrawIconEx                 = user32.NewProc("DrawIconEx")
	procDrawTextW                  = user32.NewProc("DrawTextW")
	procCreateFontIndirectW        = gdi32.NewProc("CreateFontIndirectW")
	procCreateSolidBrush           = gdi32.NewProc("CreateSolidBrush")
	procSelectObject               = gdi32.NewProc("SelectObject")
	procSetBkMode                  = gdi32.NewProc("SetBkMode")
	procSetTextColor               = gdi32.NewProc("SetTextColor")
	procGetTextExtentPoint32W      = gdi32.NewProc("GetTextExtentPoint32W")
	procSetDIBitsToDevice          = gdi32.NewProc("SetDIBitsToDevice")
)

const (
	spiGetNonClientMetrics = 0x0029
	monitorDefaultNearest  = 2
	mdtEffectiveDPI        = 0
	swpNoActivate          = 0x0010
	swpShowWindow          = 0x0040
	bkTransparent          = 1
	diNormal               = 3
	hwndTopmost            = ^uintptr(0) // -1
	dwmCornerRoundSmall    = 3
	dtSingleLine           = 0x0020
	dtNoPrefix             = 0x0800 // "&" is just a character
	dtEndEllipsis          = 0x8000

	wsPopup        = 0x80000000
	wsExTopmost    = 0x00000008
	wsExToolWindow = 0x00000080 // not in Alt+Tab or the taskbar
	wsClipChildren = 0x02000000 // drawing it leaves its list box alone
)

// LOGFONTW describes a font.
type LOGFONTW struct {
	Height, Width, Escapement, Orientation, Weight int32
	Italic, Underline, StrikeOut, CharSet          byte
	OutPrecision, ClipPrecision, Quality, Pitch    byte
	FaceName                                       [32]uint16
}

// NONCLIENTMETRICSW holds the fonts Windows uses for menus, captions etc.
type NONCLIENTMETRICSW struct {
	CbSize                                                              uint32
	BorderWidth, ScrollWidth, ScrollHeight, CaptionWidth, CaptionHeight int32
	CaptionFont                                                         LOGFONTW
	SmCaptionWidth, SmCaptionHeight                                     int32
	SmCaptionFont                                                       LOGFONTW
	MenuWidth, MenuHeight                                               int32
	MenuFont, StatusFont, MessageFont                                   LOGFONTW
	PaddedBorderWidth                                                   int32
}

// NOTIFYICONIDENTIFIER names a tray icon.
type NOTIFYICONIDENTIFIER struct {
	CbSize   uint32
	Hwnd     windows.HWND
	UID      uint32
	GuidItem windows.GUID
}

// MONITORINFO describes a screen; Work is the part the taskbar doesn't cover.
type MONITORINFO struct {
	CbSize        uint32
	Monitor, Work windows.Rect
	Flags         uint32
}

// PAINTSTRUCT is what BeginPaint fills in.
type PAINTSTRUCT struct {
	Hdc         windows.Handle
	Erase       int32
	Paint       windows.Rect
	Restore     int32
	IncUpdate   int32
	RgbReserved [32]byte
}

// NotifyIconRect returns where a tray icon is on the screen.
func NotifyIconRect(hwnd windows.HWND, id uint32) (windows.Rect, error) {
	var r windows.Rect
	n := NOTIFYICONIDENTIFIER{Hwnd: hwnd, UID: id}
	n.CbSize = uint32(unsafe.Sizeof(n))
	hr, _, _ := procShellNotifyIconGetRect.Call(uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&r)))
	if hr != 0 {
		return r, windows.Errno(hr)
	}
	return r, nil
}

// WorkArea returns the part of r's screen that the taskbar doesn't cover.
func WorkArea(r windows.Rect) (windows.Rect, error) {
	mon, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), monitorDefaultNearest)
	mi := MONITORINFO{}
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	ok, _, err := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi)))
	if ok == 0 {
		return mi.Work, callErr("GetMonitorInfoW", err)
	}
	return mi.Work, nil
}

// ScreenDPI is the main screen's scaling right now: 96 at 100%, 144 at 150%.
// GetDpiForSystem never changes while a program runs, and neither does
// GetDpiForWindow for a hidden window, so they'd miss a change.
func ScreenDPI() (int, error) {
	corner := windows.Rect{Right: 1, Bottom: 1} // always on the main screen
	mon, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&corner)), monitorDefaultNearest)
	var x, y uint32 // always the same
	hr, _, _ := procGetDpiForMonitor.Call(mon, mdtEffectiveDPI, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y)))
	if hr != 0 {
		return 0, fmt.Errorf("GetDpiForMonitor: %w", windows.Errno(hr))
	}
	return int(x), nil
}

// ListFont makes the session list's font at a scaling: the one Windows uses in
// menus, a little bigger (13 px instead of 12 at 100%). Free it with
// DeleteObject.
func ListFont(dpi int) (windows.Handle, error) {
	m := NONCLIENTMETRICSW{}
	m.CbSize = uint32(unsafe.Sizeof(m))
	ok, _, err := procSystemParametersInfoForDpi.Call(spiGetNonClientMetrics, uintptr(m.CbSize),
		uintptr(unsafe.Pointer(&m)), 0, uintptr(dpi))
	if ok == 0 {
		return 0, callErr("SystemParametersInfoForDpi", err)
	}
	m.MenuFont.Height = int32(math.Round(float64(m.MenuFont.Height) * 13 / 12))
	f, _, err := procCreateFontIndirectW.Call(uintptr(unsafe.Pointer(&m.MenuFont)))
	if f == 0 {
		return 0, callErr("CreateFontIndirectW", err)
	}
	return windows.Handle(f), nil
}

// CreateListWindow makes a hidden window of a registered class for a popup: on
// top of everything, with small rounded corners (Windows 11).
func CreateListWindow(className *uint16, instance windows.Handle) (windows.HWND, error) {
	hwnd, err := CreateWindowEx(wsExTopmost|wsExToolWindow, className, nil,
		wsPopup|wsClipChildren, 0, 0, 0, 0, 0, 0, instance)
	if err != nil {
		return 0, err
	}
	corner := uint32(dwmCornerRoundSmall)
	// Fails before Windows 11, where the corners are just square.
	_ = windows.DwmSetWindowAttribute(hwnd, windows.DWMWA_WINDOW_CORNER_PREFERENCE,
		unsafe.Pointer(&corner), uint32(unsafe.Sizeof(corner)))
	return hwnd, nil
}

// ShowAt places a popup and shows it without activating it, then has it
// redraw.
func ShowAt(hwnd windows.HWND, x, y, w, h int) error {
	r, _, err := procSetWindowPos.Call(uintptr(hwnd), hwndTopmost, uintptr(x), uintptr(y),
		uintptr(w), uintptr(h), swpNoActivate|swpShowWindow)
	if r == 0 {
		return callErr("SetWindowPos", err)
	}
	procInvalidateRect.Call(uintptr(hwnd), 0, 0)
	return nil
}

// Canvas draws in a window with one font.
type Canvas struct {
	hdc windows.Handle
}

// Paint draws hwnd in answer to WM_PAINT.
func Paint(hwnd windows.HWND, font windows.Handle, draw func(Canvas)) {
	var ps PAINTSTRUCT
	hdc, _, _ := procBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	withFont(windows.Handle(hdc), font, draw)
	procEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
}

// Measure lets measure call TextSize for hwnd outside WM_PAINT.
func Measure(hwnd windows.HWND, font windows.Handle, measure func(Canvas)) {
	hdc, _, _ := procGetDC.Call(uintptr(hwnd))
	if hdc == 0 {
		return
	}
	withFont(windows.Handle(hdc), font, measure)
	procReleaseDC.Call(uintptr(hwnd), hdc)
}

func withFont(hdc, font windows.Handle, fn func(Canvas)) {
	old, _, _ := procSelectObject.Call(uintptr(hdc), uintptr(font))
	procSetBkMode.Call(uintptr(hdc), bkTransparent)
	fn(Canvas{hdc})
	procSelectObject.Call(uintptr(hdc), old)
}

// TextSize is how many pixels s takes.
func (c Canvas) TextSize(s string) (w, h int) {
	u := utf16Of(s)
	if len(u) == 0 {
		return 0, 0
	}
	var size struct{ W, H int32 }
	procGetTextExtentPoint32W.Call(uintptr(c.hdc), uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)),
		uintptr(unsafe.Pointer(&size)))
	return int(size.W), int(size.H)
}

// Text writes s with its top left corner at x, y, cut short with "…" if it's
// more than w wide.
func (c Canvas) Text(x, y, w int, s string, col color.NRGBA) {
	u := utf16Of(s)
	if len(u) == 0 {
		return
	}
	procSetTextColor.Call(uintptr(c.hdc), colorRef(col))
	r := windows.Rect{Left: int32(x), Top: int32(y), Right: int32(x + w), Bottom: 1 << 15} // one line; the height doesn't matter
	procDrawTextW.Call(uintptr(c.hdc), uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)), uintptr(unsafe.Pointer(&r)),
		dtSingleLine|dtNoPrefix|dtEndEllipsis)
}

// Fill paints a w×h box with its top left corner at x, y.
func (c Canvas) Fill(x, y, w, h int, col color.NRGBA) {
	brush, _, _ := procCreateSolidBrush.Call(colorRef(col))
	if brush == 0 {
		return
	}
	r := windows.Rect{Left: int32(x), Top: int32(y), Right: int32(x + w), Bottom: int32(y + h)}
	procFillRect.Call(uintptr(c.hdc), uintptr(unsafe.Pointer(&r)), brush)
	procDeleteObject.Call(brush)
}

// Picture draws w×h pixels with their top left corner at x, y. They're given
// top row first as 4 bytes each, in blue, green, red order; the fourth is
// ignored, so none are see-through.
func (c Canvas) Picture(x, y, w, h int, pixels []byte) {
	if w <= 0 || h <= 0 || len(pixels) != w*h*4 {
		return
	}
	// A negative height means rows run top to bottom.
	bi := BITMAPINFOHEADER{Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32, Compression: BI_RGB}
	bi.Size = uint32(unsafe.Sizeof(bi))
	procSetDIBitsToDevice.Call(uintptr(c.hdc), uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, 0, uintptr(h),
		uintptr(unsafe.Pointer(&pixels[0])), uintptr(unsafe.Pointer(&bi)), DIB_RGB_COLORS)
}

// Icon draws a size×size icon with its top left corner at x, y.
func (c Canvas) Icon(x, y, size int, icon windows.Handle) {
	procDrawIconEx.Call(uintptr(c.hdc), uintptr(x), uintptr(y), uintptr(icon), uintptr(size), uintptr(size),
		0, 0, diNormal)
}

// utf16Of is s as Windows takes it when the length is passed too.
func utf16Of(s string) []uint16 {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return nil // s has a zero character in it
	}
	return u[:len(u)-1]
}

// colorRef is a color as GDI takes it: 0x00BBGGRR.
func colorRef(c color.NRGBA) uintptr {
	return uintptr(c.R) | uintptr(c.G)<<8 | uintptr(c.B)<<16
}
