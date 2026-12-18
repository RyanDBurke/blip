package win

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procRegisterClassExW              = user32.NewProc("RegisterClassExW")
	procCreateWindowExW               = user32.NewProc("CreateWindowExW")
	procDefWindowProcW                = user32.NewProc("DefWindowProcW")
	procDestroyWindow                 = user32.NewProc("DestroyWindow")
	procFindWindowW                   = user32.NewProc("FindWindowW")
	procGetMessageW                   = user32.NewProc("GetMessageW")
	procTranslateMessage              = user32.NewProc("TranslateMessage")
	procDispatchMessageW              = user32.NewProc("DispatchMessageW")
	procPostMessageW                  = user32.NewProc("PostMessageW")
	procPostQuitMessage               = user32.NewProc("PostQuitMessage")
	procCreatePopupMenu               = user32.NewProc("CreatePopupMenu")
	procAppendMenuW                   = user32.NewProc("AppendMenuW")
	procSetMenuItemInfoW              = user32.NewProc("SetMenuItemInfoW")
	procCheckMenuRadioItem            = user32.NewProc("CheckMenuRadioItem")
	procTrackPopupMenu                = user32.NewProc("TrackPopupMenu")
	procDestroyMenu                   = user32.NewProc("DestroyMenu")
	procSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	procGetCursorPos                  = user32.NewProc("GetCursorPos")
	procCreateIconIndirect            = user32.NewProc("CreateIconIndirect")
	procDestroyIcon                   = user32.NewProc("DestroyIcon")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetDpiForSystem               = user32.NewProc("GetDpiForSystem")
	procGetSystemMetricsForDpi        = user32.NewProc("GetSystemMetricsForDpi")
	procSetTimer                      = user32.NewProc("SetTimer")
	procKillTimer                     = user32.NewProc("KillTimer")
	procRegisterWindowMessageW        = user32.NewProc("RegisterWindowMessageW")
)

// SetTimer makes Windows send WM_TIMER (with wParam = id) to hwnd every
// interval milliseconds, until KillTimer. Setting the same id again restarts it.
func SetTimer(hwnd windows.HWND, id uintptr, intervalMs uint32) error {
	r, _, err := procSetTimer.Call(uintptr(hwnd), id, uintptr(intervalMs), 0)
	if r == 0 {
		return callErr("SetTimer", err)
	}
	return nil
}

// KillTimer stops a timer started by SetTimer.
func KillTimer(hwnd windows.HWND, id uintptr) {
	procKillTimer.Call(uintptr(hwnd), id)
}

// RegisterClassEx registers a window class and returns its atom.
func RegisterClassEx(wc *WNDCLASSEXW) (uint16, error) {
	wc.CbSize = uint32(unsafe.Sizeof(*wc))
	r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(wc)))
	if r == 0 {
		return 0, callErr("RegisterClassExW", err)
	}
	return uint16(r), nil
}

// CreateWindowEx creates a window: the hidden one, and the hover popup.
func CreateWindowEx(exStyle uint32, className, title *uint16, style uint32,
	x, y, w, h int32, parent windows.HWND, menu, instance windows.Handle) (windows.HWND, error) {
	r, _, err := procCreateWindowExW.Call(
		uintptr(exStyle), uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)),
		uintptr(style), uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		uintptr(parent), uintptr(menu), uintptr(instance), 0)
	if r == 0 {
		return 0, callErr("CreateWindowExW", err)
	}
	return windows.HWND(r), nil
}

// DefWindowProc gives a message Windows' default handling.
func DefWindowProc(hwnd windows.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	r, _, _ := procDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

// DestroyWindow destroys a window; Windows then sends it WM_DESTROY.
func DestroyWindow(hwnd windows.HWND) error {
	r, _, err := procDestroyWindow.Call(uintptr(hwnd))
	if r == 0 {
		return callErr("DestroyWindow", err)
	}
	return nil
}

// FindWindow returns the first top-level window with this class name, or 0.
func FindWindow(className string) windows.HWND {
	p, err := windows.UTF16PtrFromString(className)
	if err != nil {
		return 0
	}
	r, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(p)), 0)
	return windows.HWND(r)
}

// GetMessage waits for the next message. It returns false when WM_QUIT arrives.
func GetMessage(msg *MSG) (bool, error) {
	r, _, err := procGetMessageW.Call(uintptr(unsafe.Pointer(msg)), 0, 0, 0)
	switch int32(r) {
	case -1:
		return false, callErr("GetMessageW", err)
	case 0:
		return false, nil
	}
	return true, nil
}

// TranslateMessage turns key presses into character messages.
func TranslateMessage(msg *MSG) {
	procTranslateMessage.Call(uintptr(unsafe.Pointer(msg)))
}

// DispatchMessage sends a message on to its window procedure.
func DispatchMessage(msg *MSG) {
	procDispatchMessageW.Call(uintptr(unsafe.Pointer(msg)))
}

// PostMessage queues a message for a window without waiting for it.
func PostMessage(hwnd windows.HWND, msg uint32, wParam, lParam uintptr) error {
	r, _, err := procPostMessageW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	if r == 0 {
		return callErr("PostMessageW", err)
	}
	return nil
}

// PostQuitMessage makes the thread's GetMessage loop end.
func PostQuitMessage(exitCode int32) {
	procPostQuitMessage.Call(uintptr(exitCode))
}

// CreatePopupMenu creates an empty pop-up menu.
func CreatePopupMenu() (windows.Handle, error) {
	r, _, err := procCreatePopupMenu.Call()
	if r == 0 {
		return 0, callErr("CreatePopupMenu", err)
	}
	return windows.Handle(r), nil
}

// AppendMenu adds an item to a menu.
func AppendMenu(menu windows.Handle, flags uint32, id uintptr, text string) error {
	p, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return err
	}
	r, _, err := procAppendMenuW.Call(uintptr(menu), uintptr(flags), id, uintptr(unsafe.Pointer(p)))
	if r == 0 {
		return callErr("AppendMenuW", err)
	}
	return nil
}

// SetMenuBitmap puts a picture (from CreateMenuBitmap) beside the menu item
// with the given ID. The menu doesn't own it: free it after the menu.
func SetMenuBitmap(menu windows.Handle, id uint32, bmp windows.Handle) error {
	mi := MENUITEMINFOW{FMask: MIIM_BITMAP, HbmpItem: bmp}
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	r, _, err := procSetMenuItemInfoW.Call(uintptr(menu), uintptr(id), 0, uintptr(unsafe.Pointer(&mi)))
	if r == 0 {
		return callErr("SetMenuItemInfoW", err)
	}
	return nil
}

// CheckMenuRadioItem marks one of the menu items with IDs first to last with a
// bullet, and unmarks the others.
func CheckMenuRadioItem(menu windows.Handle, first, last, check uint32) {
	procCheckMenuRadioItem.Call(uintptr(menu), uintptr(first), uintptr(last), uintptr(check), 0)
}

// TrackPopupMenu shows a menu and, with TPM_RETURNCMD, returns the chosen
// item's ID, or 0 if the menu was dismissed.
func TrackPopupMenu(menu windows.Handle, flags uint32, x, y int32, hwnd windows.HWND) uint32 {
	r, _, _ := procTrackPopupMenu.Call(uintptr(menu), uintptr(flags), uintptr(x), uintptr(y), 0, uintptr(hwnd), 0)
	return uint32(r)
}

// DestroyMenu frees a menu.
func DestroyMenu(menu windows.Handle) {
	procDestroyMenu.Call(uintptr(menu))
}

// SetForegroundWindow brings a window to the front.
func SetForegroundWindow(hwnd windows.HWND) bool {
	r, _, _ := procSetForegroundWindow.Call(uintptr(hwnd))
	return r != 0
}

// GetCursorPos returns the mouse position in screen pixels.
func GetCursorPos() (POINT, error) {
	var pt POINT
	r, _, err := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	if r == 0 {
		return pt, callErr("GetCursorPos", err)
	}
	return pt, nil
}

// DestroyIcon frees an icon made by CreateIconFromBGRA.
func DestroyIcon(icon windows.Handle) {
	procDestroyIcon.Call(uintptr(icon))
}

// SetPerMonitorDPIAware makes the process per-monitor DPI aware (v2), so icons
// and menus are sized in real pixels instead of being stretched by Windows.
// It must run before any window is created.
func SetPerMonitorDPIAware() error {
	r, _, err := procSetProcessDpiAwarenessContext.Call(DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2)
	if r == 0 {
		return callErr("SetProcessDpiAwarenessContext", err)
	}
	return nil
}

// SmallIconSize returns the tray icon size in pixels for the system DPI:
// 16 at 100% scaling, 24 at 150%, 32 at 200%.
func SmallIconSize() int {
	dpi, _, _ := procGetDpiForSystem.Call()
	r, _, _ := procGetSystemMetricsForDpi.Call(SM_CXSMICON, dpi)
	if r == 0 {
		return 16
	}
	return int(r)
}

// RegisterWindowMessage returns the message number for a name shared by every
// program, such as "TaskbarCreated", which Explorer broadcasts when it
// (re)starts.
func RegisterWindowMessage(name string) (uint32, error) {
	r, _, err := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(name))))
	if r == 0 {
		return 0, callErr("RegisterWindowMessageW", err)
	}
	return uint32(r), nil
}
