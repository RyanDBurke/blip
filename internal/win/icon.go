package win

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procCreateDIBSection = gdi32.NewProc("CreateDIBSection")
	procCreateBitmap     = gdi32.NewProc("CreateBitmap")
	procDeleteObject     = gdi32.NewProc("DeleteObject")
)

// CreateIconFromBGRA makes a Windows icon from w×h pixels, given top row first
// as 4 bytes per pixel in blue, green, red, alpha order (straight alpha, as
// icons expect). Free it with DestroyIcon.
func CreateIconFromBGRA(w, h int, bgra []byte) (windows.Handle, error) {
	if w <= 0 || h <= 0 || len(bgra) != w*h*4 {
		return 0, fmt.Errorf("CreateIconFromBGRA: %d bytes for %d×%d", len(bgra), w, h)
	}

	// The color bitmap: 32 bits per pixel. A negative height means rows run
	// top to bottom, matching Go images.
	bi := BITMAPINFOHEADER{
		Width:       int32(w),
		Height:      -int32(h),
		Planes:      1,
		BitCount:    32,
		Compression: BI_RGB,
	}
	bi.Size = uint32(unsafe.Sizeof(bi))
	var bits unsafe.Pointer
	color, _, err := procCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&bi)), DIB_RGB_COLORS,
		uintptr(unsafe.Pointer(&bits)), 0, 0)
	if color == 0 || bits == nil {
		return 0, callErr("CreateDIBSection", err)
	}
	defer procDeleteObject.Call(color)
	copy(unsafe.Slice((*byte)(bits), len(bgra)), bgra)

	// The mask bitmap: 1 bit per pixel, all zero. With a 32-bit color bitmap,
	// Windows uses its alpha channel for transparency instead of the mask.
	mask, _, err := procCreateBitmap.Call(uintptr(w), uintptr(h), 1, 1, 0)
	if mask == 0 {
		return 0, callErr("CreateBitmap", err)
	}
	defer procDeleteObject.Call(mask)

	// CreateIconIndirect copies both bitmaps, so they're freed above.
	ii := ICONINFO{FIcon: 1, HbmMask: windows.Handle(mask), HbmColor: windows.Handle(color)}
	icon, _, err := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	if icon == 0 {
		return 0, callErr("CreateIconIndirect", err)
	}
	return windows.Handle(icon), nil
}
