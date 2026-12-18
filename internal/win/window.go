package win

import (
	"sync"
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

// AUDIT_0037: needs a doc comment that starts with its name (see docs/audit.md)

// GetWindow's relationships.
const GW_OWNER = 4

// AUDIT_0037: needs a doc comment that starts with its name (see docs/audit.md)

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

var (
	procGetConsoleTitleW = kernel32.NewProc("GetConsoleTitleW")
	procSetConsoleTitleW = kernel32.NewProc("SetConsoleTitleW")
)

// consoleMu keeps the functions below from overlapping: a process can only
// be attached to one console at a time.
var consoleMu sync.Mutex

// attachConsole attaches this process to process pid's console, runs fn and
// detaches again. It reports false if the process has no console.
func attachConsole(pid uint32, fn func()) bool {
	consoleMu.Lock()
	defer consoleMu.Unlock()
	// AUDIT_0029: while attached, this program also gets that console's Ctrl+C and close (see docs/audit.md)
	r, _, _ := procAttachConsole.Call(uintptr(pid))
	if r == 0 {
		return false
	}
	defer procFreeConsole.Call()
	fn()
	return true
}

// ConsoleOf returns another process's console window (the window Windows
// made for its console) and the console's title, which Windows Terminal shows
// as the tab's name. It briefly attaches this process to that console, so it
// must only run in a program that has no console of its own (blip-tray). It
// returns 0 and "" if the process has no console.
func ConsoleOf(pid uint32) (hwnd windows.HWND, title string) {
	attachConsole(pid, func() {
		r, _, _ := procGetConsoleWindow.Call()
		hwnd = windows.HWND(r)
		title = consoleTitle()
	})
	return hwnd, title
}

// SwapConsoleTitle sets the title of process pid's console to to, but only
// if it is still from, so a title the process set meanwhile isn't
// overwritten. Like ConsoleOf, it's only for blip-tray.
func SwapConsoleTitle(pid uint32, from, to string) bool {
	swapped := false
	attachConsole(pid, func() {
		if consoleTitle() != from {
			return
		}
		p, err := windows.UTF16PtrFromString(to)
		if err != nil {
			return
		}
		r, _, _ := procSetConsoleTitleW.Call(uintptr(unsafe.Pointer(p)))
		swapped = r != 0
	})
	return swapped
}

// consoleTitle returns the title of the console this process is attached to.
func consoleTitle() string {
	buf := make([]uint16, 1024) // more than a tab ever shows
	n, _, _ := procGetConsoleTitleW.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf[:min(int(n), len(buf))])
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
