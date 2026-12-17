package win

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procGetWindow        = user32.NewProc("GetWindow")
	procIsIconic         = user32.NewProc("IsIconic")
	procShowWindow       = user32.NewProc("ShowWindow")
	procAttachConsole    = kernel32.NewProc("AttachConsole")
	procFreeConsole      = kernel32.NewProc("FreeConsole")
	procGetConsoleWindow = kernel32.NewProc("GetConsoleWindow")
)

// GetWindow's relationships.
const GW_OWNER = 4

// ShowWindow commands.
const SW_RESTORE = 9

// Owner returns the window that owns hwnd, or 0 if none does.
func Owner(hwnd windows.HWND) windows.HWND {
	r, _, _ := procGetWindow.Call(uintptr(hwnd), GW_OWNER)
	return windows.HWND(r)
}

// IsMinimized reports whether a window is minimized.
func IsMinimized(hwnd windows.HWND) bool {
	r, _, _ := procIsIconic.Call(uintptr(hwnd))
	return r != 0
}

// ShowWindow changes how a window is shown, e.g. SW_RESTORE to un-minimize it.
func ShowWindow(hwnd windows.HWND, cmd int32) {
	procShowWindow.Call(uintptr(hwnd), uintptr(cmd))
}

// ConsoleWindowOf returns the console window of another process: the window
// Windows made for its console. It briefly attaches this process to that
// console, so it must only run in a program that has no console of its own
// (blip-tray). It returns 0 if the process has no console.
func ConsoleWindowOf(pid uint32) windows.HWND {
	r, _, _ := procAttachConsole.Call(uintptr(pid))
	if r == 0 {
		return 0
	}
	hwnd, _, _ := procGetConsoleWindow.Call()
	procFreeConsole.Call()
	return windows.HWND(hwnd)
}

var procGetConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")

// OwnConsole reports whether this console program got a console window of
// its own, as when it's double-clicked in File Explorer, rather than sharing
// a terminal's. It counts the processes attached to the console: just this
// one means Windows made the console for it, and it closes when we exit.
func OwnConsole() bool {
	var pids [2]uint32
	n, _, _ := procGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
	return n == 1
}

var procGetClassNameW = user32.NewProc("GetClassNameW")

// ClassName returns a window's class name, e.g. "ConsoleWindowClass".
func ClassName(hwnd windows.HWND) string {
	buf := make([]uint16, 256)
	r, _, _ := procGetClassNameW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf[:r])
}
