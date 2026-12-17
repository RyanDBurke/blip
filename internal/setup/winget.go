package setup

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows/registry"
)

// winget installs Blip into its own package folder and replaces or deletes
// the files there on upgrade and uninstall. Windows won't allow that while
// blip-tray.exe is running from there, so winget would fail (TODO061).
//
// Instead, a tray started from winget's folder copies itself to Blip's home
// folder (%LOCALAPPDATA%\Blip, where zip installs run it too), remembers
// where winget's original is, and runs the home copy. winget's files stay
// free. The home copy watches the original: when an upgrade replaces it, the
// tray restarts through it (which copies the new version home); when an
// uninstall deletes it, the tray exits.

// wingetTrayValue, in HKCU\Software\Blip, is winget's blip-tray.exe.
const wingetTrayValue = "WingetTray"

// TrayStart is what a starting blip-tray should do.
type TrayStart int

const (
	// RunHere: run as usual.
	RunHere TrayStart = iota
	// MoveHome: started from winget's folder; copy it home (MoveHome), start
	// the home copy and exit.
	MoveHome
	// Refresh: the home copy, but winget's original has changed (an upgrade
	// while Blip wasn't running): start the original instead, which moves
	// the new version home.
	Refresh
)

// PlanTrayStart decides what a tray at exe should do, given Blip's home
// folder and winget's tray (wingetTray, "" if none is recorded).
func PlanTrayStart(exe, home, wingetTray string) TrayStart {
	if managedByWinget(filepath.Dir(exe)) {
		return MoveHome
	}
	if wingetTray == "" || !samePath(filepath.Dir(exe), home) {
		return RunHere
	}
	if same, err := sameContents(exe, wingetTray); err == nil && !same {
		return Refresh
	}
	return RunHere
}

// HomeTray is the tray program in Blip's home folder.
func HomeTray(home string) string {
	return filepath.Join(home, "blip-tray.exe")
}

// MoveTrayHome copies winget's tray (exe) to the home folder, unless the
// copy there is already the same, and records exe as winget's tray.
func MoveTrayHome(exe, home string) error {
	if _, err := copyTrayHome(exe, home); err != nil {
		return err
	}
	return setWingetTray(exe)
}

// copyTrayHome copies exe to the home folder unless the copy there is
// already the same, and reports whether it copied.
func copyTrayHome(exe, home string) (copied bool, err error) {
	if same, err := sameContents(exe, HomeTray(home)); err == nil && same {
		return false, nil
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		return false, err
	}
	if err := os.MkdirAll(home, 0o755); err != nil {
		return false, err
	}
	if err := replaceFile(HomeTray(home), data); err != nil {
		return false, fmt.Errorf("copy blip-tray.exe home: %w", err)
	}
	return true, nil
}

// WingetTray returns winget's blip-tray.exe as recorded by MoveTrayHome, or
// "" if there's none or it no longer exists (winget uninstalled it; the
// record is then removed).
func WingetTray() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, blipKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	path, _, err := k.GetStringValue(wingetTrayValue)
	if err != nil {
		return ""
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		k.DeleteValue(wingetTrayValue)
		return ""
	}
	return path
}

func setWingetTray(exe string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, blipKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(wingetTrayValue, exe)
}

// forgetWingetTray removes the record, when Blip is installed from a zip:
// the home tray is then the zip's, not a copy of winget's.
func forgetWingetTray() {
	k, err := registry.OpenKey(registry.CURRENT_USER, blipKey, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	k.DeleteValue(wingetTrayValue)
}

// WatchTray checks path every interval and calls changed once it's deleted
// (gone) or replaced (a different size or modification time), then returns.
// It only reports gone after the file has been missing for goneAfter checks
// in a row: an upgrade may delete the old files before writing new ones.
func WatchTray(path string, every time.Duration, changed func(gone bool)) {
	const goneAfter = 3
	first, err := os.Stat(path)
	if err != nil {
		changed(true)
		return
	}
	missing := 0
	for range time.Tick(every) {
		now, err := os.Stat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if missing++; missing >= goneAfter {
				changed(true)
				return
			}
		case err != nil:
			// Mid-replace, or briefly unreadable: look again later.
		case now.Size() != first.Size() || !now.ModTime().Equal(first.ModTime()):
			changed(false)
			return
		default:
			missing = 0
		}
	}
}

// StartProgram starts exe with args, detached, so it outlives this process.
func StartProgram(exe string, args ...string) error {
	return startDetached(exe, args...)
}

// sameContents reports whether two files hold the same bytes.
func sameContents(a, b string) (bool, error) {
	da, err := os.ReadFile(a)
	if err != nil {
		return false, err
	}
	db, err := os.ReadFile(b)
	if err != nil {
		return false, err
	}
	return bytes.Equal(da, db), nil
}
