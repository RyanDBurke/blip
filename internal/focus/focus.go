// Package focus brings a Claude Code session's window to the front, and its
// tab in Windows Terminal, starting from the session's claude.exe process ID.
package focus

import (
	"errors"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/logfile"
	"github.com/RyanDBurke/blip/internal/win"
)

// ErrNotFound means no window could be found for the session.
var ErrNotFound = errors.New("couldn't find the session's window")

// terminalClass is the class of Windows Terminal's windows.
const terminalClass = "CASCADIA_HOSTING_WINDOW_CLASS"

// Session brings the window running claude.exe (process pid) to the front,
// restoring it if minimized. In Windows Terminal it then switches to the
// session's tab, in the background (see switchTab).
func Session(pid uint32) error {
	hwnd, title := find(pid)
	if hwnd == 0 {
		return ErrNotFound
	}
	if win.IsMinimized(hwnd) {
		win.ShowWindow(hwnd, win.SW_RESTORE)
	}
	win.SetForegroundWindow(hwnd)
	if title != "" && win.ClassName(hwnd) == terminalClass {
		// Off the tray's thread: UI Automation waits on Windows Terminal,
		// and the tray must not freeze if Windows Terminal is slow.
		// AUDIT_0013: panics here are not logged with a stack trace, or not at all (see docs/audit.md)
		go func() {
			if err := switchTab(hwnd, pid, title); err != nil {
				logfile.Printf("switch to claude.exe %d's tab: %v", pid, err)
			}
		}()
	}
	return nil
}

// AUDIT_0019: important and untested (see docs/audit.md)

// find returns the top-level window that shows the session running in pid,
// or 0. It tries, in order:
//
//  1. The owner of the process's console window. Windows Terminal gives each
//     tab a hidden "pseudo console" window owned by the terminal's own window.
//     For this one it also returns the console's title, which is the tab's.
//  2. The console window itself, for the classic console (conhost).
//  3. The nearest parent process with a visible window, e.g. VS Code.
func find(pid uint32) (hwnd windows.HWND, title string) {
	if pid == 0 {
		return 0, ""
	}
	if console, title := win.ConsoleOf(pid); console != 0 {
		if owner := win.Owner(console); owner != 0 && windows.IsWindowVisible(owner) {
			return owner, title
		}
		if win.ClassName(console) == "ConsoleWindowClass" && windows.IsWindowVisible(console) {
			return console, ""
		}
	}
	for depth := 0; depth < 8 && pid != 0; depth++ {
		name, parent := process(pid)
		// Explorer's windows (taskbar, desktop) are never the session's.
		if name == "" || strings.EqualFold(name, "explorer.exe") {
			break
		}
		if hwnd := windowOf(pid); hwnd != 0 {
			return hwnd, ""
		}
		pid = parent
	}
	return 0, ""
}

// AUDIT_0017: a copy of code or a name in another package; nothing checks they match (see docs/audit.md)

// process returns a process's exe name and its parent's ID.
func process(pid uint32) (name string, parent uint32) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", 0
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_PATH)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil {
		return "", 0
	}
	var pbi windows.PROCESS_BASIC_INFORMATION
	if windows.NtQueryInformationProcess(h, windows.ProcessBasicInformation,
		unsafe.Pointer(&pbi), uint32(unsafe.Sizeof(pbi)), nil) == nil {
		parent = uint32(pbi.InheritedFromUniqueProcessId)
	}
	return filepath.Base(windows.UTF16ToString(buf[:n])), parent
}

// AUDIT_0016: shared package state, wired straight to the registry and Windows (see docs/audit.md)
// AUDIT_0036: this comment is out of date (see docs/audit.md)

// search is what enumWindows looks for. Only the tray's thread calls Find,
// so one shared value is safe.
var search struct {
	pid   uint32
	found windows.HWND
}

// enumWindows is called by EnumWindows for each top-level window. It's made
// once: Go can only create a limited number of callbacks.
var enumWindows = windows.NewCallback(func(hwnd windows.HWND, _ uintptr) uintptr {
	var pid uint32
	windows.GetWindowThreadProcessId(hwnd, &pid)
	if pid == search.pid && windows.IsWindowVisible(hwnd) && win.Owner(hwnd) == 0 {
		search.found = hwnd
		return 0 // stop
	}
	return 1 // keep going
})

// windowOf returns a visible, unowned top-level window of process pid, or 0.
func windowOf(pid uint32) windows.HWND {
	search.pid, search.found = pid, 0
	windows.EnumWindows(enumWindows, nil) // "fails" when stopped early; fine
	return search.found
}
