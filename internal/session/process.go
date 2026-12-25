package session

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// stillActive is the exit code Windows reports for a process that hasn't exited.
const stillActive = 259

// Running reports whether the claude.exe behind a session (in WSL, its wsl.exe)
// is still running.
// It compares the start time too, because Windows reuses process IDs: a new
// program with the same ID isn't our Claude. If the hook never found
// claude.exe (ClaudePID is 0), or Windows won't say, it answers true, so a
// session is only dropped when Blip is sure it's gone, or by Prune after maxQuiet.
func Running(s Status) bool {
	if s.ClaudePID == 0 {
		return true
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, s.ClaudePID)
	if err != nil {
		// "Invalid parameter" means no process has that ID. Anything else
		// (e.g. access denied) means it exists but we can't look at it.
		return !errors.Is(err, windows.ERROR_INVALID_PARAMETER)
	}
	defer windows.CloseHandle(h)

	// A process that has exited can still be opened while someone holds a
	// handle to it, so check its exit code too.
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err == nil && code != stillActive {
		return false
	}

	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
		return true
	}
	if s.ClaudeStarted.IsZero() {
		return true
	}
	diff := time.Unix(0, created.Nanoseconds()).Sub(s.ClaudeStarted)
	return diff.Abs() < time.Second
}

// maxQuiet is how long a session whose claude.exe was never found is kept
// without an event. Nothing else would ever remove it if it closed without
// saying so. If it was only quiet, its next event brings it back.
const maxQuiet = 12 * time.Hour

// Prune deletes the status files of sessions whose claude.exe has gone away
// without saying so (closed window, crash, killed process): Claude Code only
// sends SessionEnd when it exits normally. It returns how many it removed.
func Prune(dir string) int {
	removed := 0
	for _, s := range ReadAll(dir) {
		abandoned := s.ClaudePID == 0 && time.Since(s.Updated) > maxQuiet
		if (abandoned || !Running(s)) && os.Remove(Path(dir, s.SessionID)) == nil {
			removed++
		}
	}
	return removed
}
