package setup

import (
	"bytes"
	"encoding/json"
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
// blip-tray.exe is running from there, so winget would fail (TODO_0061).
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
// "" if none is. The file may be gone (winget uninstalled Blip): WatchTray
// then reports it, and AfterWingetUninstall cleans up.
func WingetTray() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, blipKey, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	path, _, err := k.GetStringValue(wingetTrayValue)
	if err != nil {
		return ""
	}
	return path
}

// AfterWingetUninstall undoes what `blip install` set up, once winget has
// uninstalled Blip: winget deletes its own files but can't run Blip's
// uninstall, so the hooks would be left running a blip.exe that's gone
// (TODO_0062). It removes the hooks (backing settings.json up first), Start
// with Windows and Blip's saved settings. The caller deletes the session
// status files once the tray has closed (it would recreate them before).
//
// It does nothing but forget winget's tray if Claude Code's hooks run a
// different blip.exe (Blip was installed again another way), and nothing at
// all if winget's blip.exe still exists. It reports whether it cleaned up.
func AfterWingetUninstall(wingetTray string, now time.Time) (bool, error) {
	return afterWingetUninstall(wingetTray, SettingsPath(), now, true)
}

// afterWingetUninstall is AfterWingetUninstall with settings.json's path
// given, and the registry left alone unless system (for tests).
func afterWingetUninstall(wingetTray, settings string, now time.Time, system bool) (bool, error) {
	blipExe := filepath.Join(filepath.Dir(wingetTray), "blip.exe")
	if _, err := os.Stat(blipExe); !errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	before, exists, err := readSettings(settings)
	if err != nil {
		return false, err
	}
	hooks := exists && hasBlipHooks(before)
	if hooks && !runsCommand(before, HookCommand(blipExe)) {
		if system {
			forgetWingetTray()
		}
		return false, nil
	}
	var errs []error
	if hooks {
		errs = append(errs, removeHooksWithBackup(settings, before, now))
	}
	if !system {
		return true, errors.Join(errs...)
	}
	if hasStartEntry() {
		errs = append(errs, deleteStartEntry())
	}
	if hasBlipKey() {
		errs = append(errs, registry.DeleteKey(registry.CURRENT_USER, blipKey))
	}
	return true, errors.Join(errs...)
}

// runsCommand reports whether settings (settings.json) has a hook running
// exactly command.
func runsCommand(settings []byte, command string) bool {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false) // as Claude Code writes it: "&" stays "&"
	if enc.Encode(command) != nil {
		return false
	}
	return bytes.Contains(settings, bytes.TrimSpace(b.Bytes()))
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
// (gone) or replaced (a different size or modification time, or back after
// being missing), then returns. It only reports gone after the file has been
// missing for goneAfter checks in a row (a minute, at Blip's 5 s), because
// an upgrade may delete the old files before writing the new ones, and
// mistaking an upgrade for an uninstall would remove Blip's hooks.
func WatchTray(path string, every time.Duration, changed func(gone bool)) {
	const goneAfter = 12
	first, firstErr := os.Stat(path)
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
		case firstErr != nil || now.Size() != first.Size() || !now.ModTime().Equal(first.ModTime()):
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
