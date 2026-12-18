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

// createBitmap makes a 32-bit bitmap from w×h pixels as 4 bytes each, top row
// first. Free it with DeleteObject.
func createBitmap(w, h int, pixels []byte) (windows.Handle, error) {
	if w <= 0 || h <= 0 || len(pixels) != w*h*4 {
		return 0, fmt.Errorf("createBitmap: %d bytes for %d×%d", len(pixels), w, h)
	}
	// A negative height means rows run top to bottom, matching Go images.
	bi := BITMAPINFOHEADER{
		Width:       int32(w),
		Height:      -int32(h),
		Planes:      1,
		BitCount:    32,
		Compression: BI_RGB,
	}
	bi.Size = uint32(unsafe.Sizeof(bi))
	var bits unsafe.Pointer
	bmp, _, err := procCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&bi)), DIB_RGB_COLORS,
		uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return 0, callErr("CreateDIBSection", err)
	}
	copy(unsafe.Slice((*byte)(bits), len(pixels)), pixels)
	return windows.Handle(bmp), nil
}

// CreateIconFromBGRA makes a Windows icon from w×h pixels, given top row first
// as 4 bytes per pixel in blue, green, red, alpha order (straight alpha, as
// icons expect). Free it with DestroyIcon.
func CreateIconFromBGRA(w, h int, bgra []byte) (windows.Handle, error) {
	color, err := createBitmap(w, h, bgra)
	if err != nil {
		return 0, err
	}
	defer DeleteObject(color)

	// The mask bitmap: 1 bit per pixel, all zero. With a 32-bit color bitmap,
	// Windows uses its alpha channel for transparency instead of the mask.
	mask, _, err := procCreateBitmap.Call(uintptr(w), uintptr(h), 1, 1, 0)
	if mask == 0 {
		return 0, callErr("CreateBitmap", err)
	}
	defer procDeleteObject.Call(mask)

	// CreateIconIndirect copies both bitmaps, so they're freed above.
	ii := ICONINFO{FIcon: 1, HbmMask: windows.Handle(mask), HbmColor: color}
	icon, _, err := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	if icon == 0 {
		return 0, callErr("CreateIconIndirect", err)
	}
	return windows.Handle(icon), nil
}

// CreateMenuBitmap makes a picture for SetMenuBitmap from the same pixels
// CreateIconFromBGRA takes. Free it with DeleteObject once the menu is gone.
func CreateMenuBitmap(w, h int, bgra []byte) (windows.Handle, error) {
	return createBitmap(w, h, premultiply(bgra))
}

// premultiply scales each pixel's color by its alpha, which menu pictures
// need and icons don't.
func premultiply(bgra []byte) []byte {
	out := make([]byte, len(bgra))
	for i := 0; i+3 < len(bgra); i += 4 {
		a := int(bgra[i+3])
		for c := range 3 {
			out[i+c] = byte((int(bgra[i+c])*a + 127) / 255)
		}
		out[i+3] = bgra[i+3]
	}
	return out
}

// DeleteObject frees a bitmap.
func DeleteObject(h windows.Handle) {
	procDeleteObject.Call(uintptr(h))
}
