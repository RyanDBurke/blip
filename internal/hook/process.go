package hook

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/prefs"
)

// FindClaude walks up from this process's parent until it finds claude.exe,
// and returns its process ID and start time. Claude Code may run the hook
// through a shell (claude.exe → cmd.exe → blip.exe), so it looks a few levels
// up. It returns 0 if there's no claude.exe above us. An update may have renamed
// the file since it started (see isClaude).
//
// It asks Windows about each ancestor directly rather than listing every
// process on the PC, which took ~15 ms.
func FindClaude() (uint32, time.Time) {
	pid, info := findAncestor(uint32(os.Getppid()), lookup, isClaude)
	return pid, info.started
}

// FindWSL is FindClaude for a session in WSL, where Claude Code is a Linux
// process that Windows can't see. The wsl.exe that started this process stands
// in for it: it runs in the session's terminal and exits when that closes. It
// returns 0 if that wsl.exe has gone.
//
// Issue #133: in tmux it's the wsl.exe of the tab that first started tmux
func FindWSL() (uint32, time.Time) {
	return findWSL(uint32(os.Getppid()), lookup)
}

// findWSL is FindWSL, starting from process pid. It never looks further up than
// the first of WSL's own programs, since WSL may have been started from another
// Claude Code session. wslhost.exe runs what outlives its wsl.exe, and has no
// window, so it doesn't count.
func findWSL(pid uint32, lookup func(uint32) (procInfo, bool)) (uint32, time.Time) {
	pid, info := findAncestor(pid, lookup, func(name string) bool {
		return strings.EqualFold(name, "wsl.exe") || strings.EqualFold(name, "wslhost.exe")
	})
	if !strings.EqualFold(info.name, "wsl.exe") {
		return 0, time.Time{}
	}
	return pid, info.started
}

// findAncestor returns the first process whose exe name is wanted, out of pid,
// its parent and so on up, or 0. lookup describes a process, or reports false
// if it can't be opened.
func findAncestor(pid uint32, lookup func(uint32) (procInfo, bool), wanted func(name string) bool) (uint32, procInfo) {
	for depth := 0; depth < 8 && pid != 0; depth++ {
		info, ok := lookup(pid)
		if !ok {
			break
		}
		if wanted(info.name) {
			return pid, info
		}
		pid = info.parent
	}
	return 0, procInfo{}
}

// isClaude reports whether an exe file name is Claude Code's. Windows can't
// replace an exe that's running, so an update renames it, and Windows then
// gives the new name for the running process: claude.exe.old.<time>.<pid> from
// the native installer, claude.exe.old.<time> from npm.
func isClaude(name string) bool {
	name = strings.ToLower(name)
	return name == "claude.exe" || strings.HasPrefix(name, "claude.exe.old.")
}

// processStarted is when this process started, or the time now if Windows
// won't say. Unlike the time now, it doesn't depend on how long the event
// took to read.
func processStarted() time.Time {
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &created, &exited, &kernel, &user); err != nil {
		return time.Now()
	}
	return time.Unix(0, created.Nanoseconds())
}

type procInfo struct {
	name    string    // exe file name, e.g. "claude.exe"
	parent  uint32    // parent process ID
	started time.Time // when the process started
}

// lookup asks Windows for one process's exe name, parent and start time. It
// reports false if the process can't be opened or has exited.
//
// focus.process is nearly the same, but still describes a process that has exited,
// so that its parent can be looked at. They're separate on purpose: findAncestor
// doesn't check that a parent started before its child, as focus does, so going on
// could tie the session to the wrong claude.exe.
func lookup(pid uint32) (procInfo, bool) {
	var info procInfo
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return info, false
	}
	defer windows.CloseHandle(h)

	buf := make([]uint16, windows.MAX_PATH)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return info, false
	}
	info.name = filepath.Base(windows.UTF16ToString(buf[:n]))

	var pbi windows.PROCESS_BASIC_INFORMATION
	if err := windows.NtQueryInformationProcess(h, windows.ProcessBasicInformation,
		unsafe.Pointer(&pbi), uint32(unsafe.Sizeof(pbi)), nil); err == nil {
		info.parent = uint32(pbi.InheritedFromUniqueProcessId)
	}

	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exited, &kernel, &user); err == nil {
		info.started = time.Unix(0, created.Nanoseconds())
	}
	return info, true
}

// EnsureTray starts blip-tray.exe (from the same folder as blip.exe) if it
// isn't already running. The tray is started detached, with no handles shared
// with this process, so Claude Code never waits on it.
func EnsureTray() error {
	if trayRunning() {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("start the tray: %w", err)
	}
	cmd := trayCommand(exe)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start the tray: %w", err)
	}
	cmd.Process.Release()
	return nil
}

// trayCommand is the command that starts the blip-tray.exe next to blipExe.
func trayCommand(blipExe string) *exec.Cmd {
	dir := filepath.Dir(blipExe)
	cmd := exec.Command(filepath.Join(dir, "blip-tray.exe"))
	cmd.Dir = dir             // not the hook's folder (the user's project): Windows would keep it locked
	cmd.Env = prefs.TrayEnv() // not Claude Code's, which may hold API keys
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP,
	}
	// With Stdin/Stdout/Stderr left nil, Go gives the child the NUL device,
	// not our pipes from Claude Code.
	return cmd
}

// trayRunning reports whether blip-tray holds its single-instance mutex.
func trayRunning() bool {
	h, err := windows.OpenMutex(windows.SYNCHRONIZE, false, windows.StringToUTF16Ptr(prefs.TrayMutex))
	if err == windows.ERROR_FILE_NOT_FOUND {
		return false
	}
	if err == nil {
		windows.CloseHandle(h)
	}
	// Any other error (e.g. access denied) still means the mutex exists.
	return true
}
