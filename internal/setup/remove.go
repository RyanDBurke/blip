package setup

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// What `blip uninstall` does once the hooks are gone: close the tray for good,
// delete Blip's folder, and clear the registry.

// Issue #56: a copy of code or a name in another package; nothing checks they match

// TrayMutex is the tray's single-instance lock, a named lock in this Windows
// session: whichever blip-tray creates it first is the one that runs. While
// uninstall holds it, no tray can start, and hooks don't try to start one.
const TrayMutex = `Local\Blip.Tray`

const (
	trayWait   = 5 * time.Second // how long uninstall waits for the tray to close
	deleteWait = 5 * time.Second // how long it retries deleting the folder
)

// uninstallSteps are the parts of uninstall that touch the tray, the folder
// and the registry, so tests can swap them out.
type uninstallSteps struct {
	closeTray     func() (release func(), err error)
	deleteFiles   func() error
	clearRegistry func() error
}

// run closes the tray first: while it runs, it can write its settings back and
// its program can't be deleted. If it won't close, nothing else is removed, so
// the user can try again. A failed delete doesn't stop the rest.
func (s uninstallSteps) run() error {
	release, err := s.closeTray()
	if err != nil {
		return err
	}
	defer release()
	return errors.Join(s.deleteFiles(), s.clearRegistry())
}

// errTrayRunning is uninstall's error when the tray doesn't close.
var errTrayRunning = errors.New("the Blip in the tray didn't close, so its programs and settings are still there.\n" +
	"End blip-tray.exe in Task Manager, then uninstall again")

// lockTray asks the tray to close, with stop, and takes its lock (name), so
// another can't start until release is called. It fails if the lock is still
// taken after wait.
func lockTray(name string, stop func(), wait time.Duration) (release func(), err error) {
	for end := time.Now().Add(wait); ; time.Sleep(100 * time.Millisecond) {
		stop()
		h, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(name))
		if err == nil {
			return func() { windows.CloseHandle(h) }, nil
		}
		// ERROR_ALREADY_EXISTS still gives a handle, which would keep the
		// lock alive after the tray has gone.
		if h != 0 {
			windows.CloseHandle(h)
		}
		if time.Now().After(end) {
			return nil, errTrayRunning
		}
	}
}

// canDeleteDataDir reports whether dir looks safe to delete whole: an
// absolute path to a folder named Blip. home.Dir always gives one; this makes
// sure, since everything in dir is deleted.
func canDeleteDataDir(dir string) bool {
	return filepath.IsAbs(dir) && strings.EqualFold(filepath.Base(dir), "Blip")
}

// removeDataDir deletes Blip's folder, dir, from inside blip.exe (exe), which
// may be running from it. Windows won't delete a running program but does let
// it be moved, so blip.exe moves itself out first, and the moved file is
// deleted once it has exited.
func removeDataDir(dir, exe string) error {
	if !canDeleteDataDir(dir) {
		return fmt.Errorf("won't delete %q: not Blip's folder", dir)
	}
	if sameDir(filepath.Dir(exe), dir) {
		// If it can't be moved, deleting the folder fails and says so.
		if moved, err := moveAside(exe, os.TempDir(), filepath.Dir(dir)); err == nil {
			// Failing only leaves an unused file behind, so it isn't reported.
			defer deleteAfterExit(moved)
		}
	}
	return deleteFolder(dir, deleteWait)
}

// sameDir reports whether a and b are the same folder, however they're written.
func sameDir(a, b string) bool {
	fa, errA := os.Stat(a)
	fb, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(fa, fb)
}

// asidePrefix starts the name moveAside gives a program.
const asidePrefix = "blip-uninstall-"

// moveAside moves exe, which may be running, to the first of dirs that takes
// it: a file can only be moved this way within its drive, and %TEMP% may be on
// another one. It returns the new path.
func moveAside(exe string, dirs ...string) (moved string, err error) {
	var errs []error
	for _, dir := range dirs {
		moved := filepath.Join(dir, fmt.Sprintf("%s%d.exe", asidePrefix, os.Getpid()))
		err := os.Rename(exe, moved)
		if err == nil {
			return moved, nil
		}
		errs = append(errs, err)
	}
	return "", errors.Join(errs...)
}

// deleteFolder deletes dir and everything in it, trying again for up to wait:
// a hook that's finishing, or an antivirus scan, can keep a file in use for a
// moment. Links inside are removed without following them.
func deleteFolder(dir string, wait time.Duration) error {
	if !canDeleteDataDir(dir) {
		return fmt.Errorf("won't delete %q: not Blip's folder", dir)
	}
	// Windows won't delete a folder that's a running program's current one,
	// and this program may have been started in it.
	os.Chdir(filepath.Dir(dir))
	for end := time.Now().Add(wait); ; time.Sleep(100 * time.Millisecond) {
		err := os.RemoveAll(dir)
		if err == nil {
			return nil
		}
		if time.Now().After(end) {
			return &folderError{dir, err}
		}
	}
}

// folderError says in plain words why Blip's folder couldn't be deleted.
type folderError struct {
	dir string
	err error
}

func (e *folderError) Unwrap() error { return e.err }

func (e *folderError) Error() string {
	path, reason := e.dir, e.err.Error()
	var pe *fs.PathError
	if errors.As(e.err, &pe) {
		path, reason = pe.Path, pe.Err.Error()
	}
	name := "The folder"
	if rel, err := filepath.Rel(e.dir, path); err == nil && rel != "." {
		name = rel
	}
	why := fmt.Sprintf("%s can't be deleted: %s", name, reason)
	fix := "Delete the folder yourself."
	if errors.Is(e.err, windows.ERROR_SHARING_VIOLATION) {
		why = name + " is being used by another program."
		fix = "Close that program, then delete the folder yourself."
		if name == "The folder" {
			why = "The folder is being used by another program, such as a terminal that's open in it."
		}
	}
	return fmt.Sprintf("Blip is uninstalled, but this folder couldn't be deleted:\n  %s\n  %s\n%s", e.dir, why, fix)
}

// deleteAfterExit deletes file, a program moveAside moved, once this process
// has exited: it's the program that's running. A hidden PowerShell waits for
// this process, then deletes it.
func deleteAfterExit(file string) error {
	name := strings.ToLower(filepath.Base(file))
	if !filepath.IsAbs(file) || !strings.HasPrefix(name, asidePrefix) || filepath.Ext(name) != ".exe" {
		return fmt.Errorf("won't delete %q: not a program uninstall moved", file)
	}
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	quoted := "'" + strings.ReplaceAll(file, "'", "''") + "'"
	script := fmt.Sprintf(
		"Wait-Process -Id %d -ErrorAction SilentlyContinue; "+
			"for ($i = 0; $i -lt 50 -and [IO.File]::Exists(%s); $i++) { "+
			"try { [IO.File]::Delete(%s) } catch { Start-Sleep -Milliseconds 200 } }",
		os.Getpid(), quoted, quoted)
	// The full path, so a powershell.exe elsewhere on PATH is never run.
	cmd := exec.Command(filepath.Join(system, `WindowsPowerShell\v1.0\powershell.exe`),
		"-NoProfile", "-NonInteractive", "-EncodedCommand", encodePS(script))
	cmd.Dir = system // not a folder someone may want to delete
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NO_WINDOW,
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// encodePS encodes a PowerShell script for -EncodedCommand (UTF-16LE,
// base64), so no quoting rules apply.
func encodePS(script string) string {
	u := utf16.Encode([]rune(script))
	b := make([]byte, 2*len(u))
	for i, c := range u {
		b[2*i] = byte(c)
		b[2*i+1] = byte(c >> 8)
	}
	return base64.StdEncoding.EncodeToString(b)
}

// clearRegistry removes everything Blip keeps in the registry. It looks again
// at what's there: the tray may have saved something since the question.
func clearRegistry() error {
	var errs []error
	add := func(what string, err error) {
		if err != nil {
			errs = append(errs, fmt.Errorf("remove %s: %w", what, err))
		}
	}
	if hasStartEntry() {
		add("Start with Windows", deleteStartEntry())
	}
	RemoveCheck()
	if hasBlipKey() {
		add("saved settings", registry.DeleteKey(registry.CURRENT_USER, blipKey))
	}
	add("the Installed apps entry", unregisterApp())
	return errors.Join(errs...)
}

// uninstallLog is where a failed uninstall leaves its message. Blip's own log
// is in the folder being deleted, and winget may not show what Blip prints.
func uninstallLog() string {
	return filepath.Join(os.TempDir(), "blip-uninstall.log")
}

// UninstallFailed puts err, which stopped uninstall before it began, in
// uninstall's error file too, and returns it naming that file.
func UninstallFailed(version string, now time.Time, err error) error {
	return withErrorFile(uninstallLog(), version, now, func() error { return err })
}

// withErrorFile runs f. If it fails, the message also goes in the file at
// path, which the returned error names. An earlier run's file is deleted first.
func withErrorFile(path, version string, now time.Time, f func() error) error {
	os.Remove(path)
	err := f()
	if err == nil {
		return nil
	}
	text := fmt.Sprintf("%s blip uninstall %s\n%v\n", now.Format("2006-01-02 15:04:05"), version, err)
	if os.WriteFile(path, []byte(strings.ReplaceAll(text, "\n", "\r\n")), 0o600) != nil {
		return err
	}
	return fmt.Errorf("%w\n(This message is also in %s)", err, path)
}
