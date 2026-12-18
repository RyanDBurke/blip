package setup

import (
	"encoding/base64"
	"errors"
	"fmt"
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

// Blip's entry in Settings → Apps → Installed apps (the old "Add or Remove
// Programs"), for installs from the zip (TODO_0060). winget lists its own
// installs itself. Under HKCU, so no admin rights are needed.
const appsKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Blip`

const repoURL = "https://github.com/RyanDBurke/blip"

// appEntry is what Installed apps shows for Blip installed in dir.
type appEntry struct {
	strs   map[string]string
	dwords map[string]uint32
}

// newAppEntry describes Blip installed in dir: version (e.g. "v0.3.1"), the
// programs' total size in bytes, and when.
func newAppEntry(dir, version string, size int64, now time.Time) appEntry {
	exe := filepath.Join(dir, "blip.exe")
	return appEntry{
		strs: map[string]string{
			"DisplayName":          "Blip",
			"DisplayVersion":       strings.TrimPrefix(version, "v"),
			"Publisher":            "RyanDBurke",
			"DisplayIcon":          exe + ",0",
			"InstallLocation":      dir,
			"InstallDate":          now.Format("20060102"),
			"UninstallString":      `"` + exe + `" uninstall`,
			"QuietUninstallString": `"` + exe + `" uninstall --yes`,
			"URLInfoAbout":         repoURL,
			"HelpLink":             repoURL + "/issues",
		},
		dwords: map[string]uint32{
			"NoModify":      1,
			"NoRepair":      1,
			"EstimatedSize": uint32((size + 1023) / 1024), // in KB
		},
	}
}

// registerApp adds Blip installed in dir to Installed apps, or updates its
// entry. It reports whether the entry was new.
func registerApp(dir, version string, now time.Time) (added bool, err error) {
	var size int64
	for _, name := range Programs {
		if fi, err := os.Stat(filepath.Join(dir, name)); err == nil {
			size += fi.Size()
		}
	}
	e := newAppEntry(dir, version, size, now)

	k, existed, err := registry.CreateKey(registry.CURRENT_USER, appsKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer k.Close()
	if existed {
		// Keep the date Blip was first installed.
		if date, _, err := k.GetStringValue("InstallDate"); err == nil && date != "" {
			e.strs["InstallDate"] = date
		}
	}
	var errs []error
	for name, v := range e.strs {
		errs = append(errs, k.SetStringValue(name, v))
	}
	for name, v := range e.dwords {
		errs = append(errs, k.SetDWordValue(name, v))
	}
	return !existed, errors.Join(errs...)
}

// appRegistered reports whether Blip has an entry in Installed apps.
func appRegistered() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, appsKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	k.Close()
	return true
}

// unregisterApp removes Blip's entry from Installed apps, if there is one.
func unregisterApp() error {
	err := registry.DeleteKey(registry.CURRENT_USER, appsKey)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}

// canDeleteDataDir reports whether dir looks safe to delete whole: an
// absolute path to a folder named Blip (it's %LOCALAPPDATA%\Blip; a relative
// "Blip" would mean LOCALAPPDATA wasn't set).
func canDeleteDataDir(dir string) bool {
	return filepath.IsAbs(dir) && strings.EqualFold(filepath.Base(dir), "Blip")
}

// deleteAfterExit deletes dir and everything in it once this process has
// exited: blip.exe may be running from it, and Windows won't delete a running
// program. A hidden PowerShell waits for this process, then deletes the
// folder (.NET's recursive delete removes links inside it without following
// them).
func deleteAfterExit(dir string) error {
	if !canDeleteDataDir(dir) {
		return fmt.Errorf("won't delete %q: not Blip's folder", dir)
	}
	script := fmt.Sprintf(
		"Wait-Process -Id %d -ErrorAction SilentlyContinue; "+
			"Start-Sleep -Milliseconds 500; "+
			"[IO.Directory]::Delete('%s', $true)",
		os.Getpid(), strings.ReplaceAll(dir, "'", "''"))
	// AUDIT_0028: use the full System32 path; a failed delete is also silent (see docs/audit.md)
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-EncodedCommand", encodePS(script))
	cmd.Dir = os.TempDir() // not inside dir, which would stop it being deleted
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
