package focus

import (
	"fmt"
	"runtime"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/win"
)

// Windows Terminal can't say which tab runs which process, but each tab is
// named after its console's title, which Blip can read (TODO_0052). Claude
// Code keeps that title set to the conversation's, e.g. "✳ Fix the login
// bug". So switchTab finds the tab with the session's title through UI
// Automation and selects it, as a click on the tab would.
//
// Tabs it can't find are left alone (the window is already in front): a tab
// the user renamed, a profile that ignores the program's title, or a session
// in a split pane that isn't the tab's focused one.

const (
	// markerWait is how long to wait for Windows Terminal to show a
	// temporary title (see switchTab); it usually takes well under 100 ms.
	markerWait = time.Second
	// markerPoll is how often to look for it.
	markerPoll = 25 * time.Millisecond
)

// switchTab selects the tab of the session running in pid in Windows
// Terminal window hwnd. title is the session console's title, read just
// before. It runs on its own goroutine and may take up to about a second.
func switchTab(hwnd windows.HWND, pid uint32, title string) error {
	// COM is set up per thread, so stay on one; UI Automation clients should
	// use the multithreaded apartment.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err != nil {
		if err != syscall.Errno(windows.S_FALSE) { // S_FALSE: already set up
			return fmt.Errorf("start COM: %w", err)
		}
	}
	defer windows.CoUninitialize()

	uia, err := win.NewUIA()
	if err != nil {
		return err
	}
	defer uia.Release()

	for try := range 2 {
		if try > 0 {
			// No tab had the title. Claude Code may have just changed it
			// (its spinner turns while it works): read it once more.
			if _, title = win.ConsoleOf(pid); title == "" {
				return nil
			}
		}
		tabs, names, err := tabNames(uia, hwnd)
		if err != nil {
			return err
		}
		i := matching(names, title)
		switch {
		case len(i) == 1:
			err = tabs[i[0]].Select()
			win.ReleaseAll(tabs)
			return err
		case len(i) > 1:
			win.ReleaseAll(tabs)
			return selectByMarker(uia, hwnd, pid, title)
		}
		win.ReleaseAll(tabs)
	}
	return nil
}

// selectByMarker handles several tabs sharing the session's title (e.g. two
// new sessions, both "✳ Claude Code"). It gives the session's console a
// title no other tab has for a moment, selects the tab that shows it, and
// puts the title back.
func selectByMarker(uia *win.UIA, hwnd windows.HWND, pid uint32, title string) error {
	marker := fmt.Sprintf("Blip: finding tab %d", pid)
	if !win.SwapConsoleTitle(pid, title, marker) {
		return nil // the title changed meanwhile; leave it
	}
	// Only puts the title back if Claude Code hasn't set a new one since.
	defer win.SwapConsoleTitle(pid, marker, title)

	for deadline := time.Now().Add(markerWait); time.Now().Before(deadline); {
		time.Sleep(markerPoll)
		tabs, names, err := tabNames(uia, hwnd)
		if err != nil {
			return err
		}
		if i := matching(names, marker); len(i) == 1 {
			err = tabs[i[0]].Select()
			win.ReleaseAll(tabs)
			return err
		}
		win.ReleaseAll(tabs)
	}
	return nil
}

// tabNames returns the tabs in window hwnd and their names. Release the tabs
// when done.
func tabNames(uia *win.UIA, hwnd windows.HWND) ([]*win.Element, []string, error) {
	tabs, err := uia.Tabs(hwnd)
	if err != nil {
		return nil, nil, err
	}
	names := make([]string, len(tabs))
	for i, t := range tabs {
		if names[i], err = t.Name(); err != nil {
			win.ReleaseAll(tabs)
			return nil, nil, err
		}
	}
	return tabs, names, nil
}

// matching returns the positions of the names equal to title.
func matching(names []string, title string) []int {
	var found []int
	for i, n := range names {
		if n == title {
			found = append(found, i)
		}
	}
	return found
}
