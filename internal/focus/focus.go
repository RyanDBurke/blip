// Package focus brings a Claude Code session's window to the front, and its
// tab in Windows Terminal, starting from the session's claude.exe process ID.
package focus

import (
	"errors"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/logfile"
	"github.com/RyanDBurke/blip/internal/win"
)

// ErrNotFound means no window could be found for the session.
var ErrNotFound = errors.New("couldn't find the session's window")

// terminalClass is the class of Windows Terminal's windows.
const terminalClass = "CASCADIA_HOSTING_WINDOW_CLASS"

// Session brings the window running claude.exe (process pid; in WSL, the
// session's wsl.exe) to the front,
// restoring it if minimized. In Windows Terminal it then switches to the
// session's tab, in the background (see switchTab); if that panics, it's
// logged and crashed is called.
func Session(pid uint32, crashed func()) error {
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
		go func() {
			defer logfile.Recover(crashed)
			if err := switchTab(hwnd, pid, title); err != nil {
				logfile.Printf("switch to process %d's tab: %v", pid, err)
			}
		}()
	}
	return nil
}

// Issue #57: important and untested

// find returns the top-level window that shows the session running in pid,
// or 0. It tries, in order:
//
//  1. The owner of the process's console window. Windows Terminal gives each
//     tab a hidden "pseudo console" window owned by the terminal's own window.
//     For this one it also returns the console's title, which is the tab's.
//  2. The console window itself, for the classic console (conhost).
//  3. The nearest parent process with a visible window, e.g. VS Code or Git
//     Bash's own window (mintty); see parentWindow.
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
	return parentWindow(pid, process, windowOf), ""
}

// maxParents is how many processes parentWindow looks at. It's only there so
// the search always ends; it has to leave room for shells started inside other
// shells, each of which adds up to three processes in Git Bash.
const maxParents = 32

// procInfo is what parentWindow needs to know about a process.
type procInfo struct {
	name    string    // exe file name, or "" if Windows can't say (it has exited)
	parent  uint32    // parent process ID
	started time.Time // when it started, or zero if Windows won't say
}

// parentWindow returns the window of process pid or of its nearest parent that
// has one, or 0. lookup describes a process, or reports false if it can't be
// opened; windowOf returns a process's window, or 0.
//
// It goes on past parents that have exited: in Git Bash there's always one
// between the shell and mintty, which has the window. Windows still knows such
// a process while another holds a handle to it, as mintty does.
func parentWindow(pid uint32, lookup func(uint32) (procInfo, bool), windowOf func(uint32) windows.HWND) windows.HWND {
	var child time.Time // when the process below pid started
	for depth := 0; depth < maxParents && pid != 0; depth++ {
		p, ok := lookup(pid)
		// Explorer's windows (taskbar, desktop) are never the session's.
		if !ok || strings.EqualFold(p.name, "explorer.exe") {
			break
		}
		// Windows reuses process IDs: a "parent" that started after its child
		// is another program that got the real parent's ID.
		if !child.IsZero() && p.started.After(child) {
			break
		}
		if hwnd := windowOf(pid); hwnd != 0 {
			return hwnd
		}
		pid, child = p.parent, p.started
	}
	return 0
}

// Issue #56: a copy of code or a name in another package; nothing checks they match

// process asks Windows for one process's exe name, parent and start time. It
// reports false if the process can't be opened. One that has exited but that
// Windows still knows has no name, but does have the rest.
func process(pid uint32) (procInfo, bool) {
	var info procInfo
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return info, false
	}
	defer windows.CloseHandle(h)

	buf := make([]uint16, windows.MAX_PATH)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) == nil {
		info.name = filepath.Base(windows.UTF16ToString(buf[:n]))
	}

	var pbi windows.PROCESS_BASIC_INFORMATION
	if windows.NtQueryInformationProcess(h, windows.ProcessBasicInformation,
		unsafe.Pointer(&pbi), uint32(unsafe.Sizeof(pbi)), nil) == nil {
		info.parent = uint32(pbi.InheritedFromUniqueProcessId)
	}

	var created, exited, kernel, user windows.Filetime
	if windows.GetProcessTimes(h, &created, &exited, &kernel, &user) == nil {
		info.started = time.Unix(0, created.Nanoseconds())
	}
	return info, true
}

// Issue #55: shared package state, wired straight to the registry and Windows
// Issue #60: this comment is out of date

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
