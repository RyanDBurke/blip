package setup

import (
	"time"

	"github.com/RyanDBurke/blip/internal/prefs"
)

// System is what install and uninstall use of Windows itself: the tray, the
// registry, and deleting Blip's folder. The tests use a fake, so they never
// touch the real ones.
type System interface {
	// TrayRunning reports whether Blip is in the tray. StopTray asks it to close
	// and waits a few seconds, but it may still be there afterward.
	TrayRunning() bool
	StopTray()
	// StartTray starts the tray program in dir and waits until it's there.
	StartTray(dir string) error
	// LockTray closes the tray, and keeps another from starting until release
	// is called.
	LockTray() (release func(), err error)

	// What Blip has in the registry: whether it starts with Windows, its own
	// settings, and its entry in Installed apps.
	HasStartEntry() bool
	HasSaved() bool
	HasApp() bool
	// AddApp adds Blip installed in dir to Installed apps, or updates its
	// entry, and reports whether it was new.
	AddApp(dir, version string, now time.Time) (added bool, err error)
	// ClearRegistry removes all three.
	ClearRegistry() error

	// DeleteFolder deletes Blip's folder, dir, which exe (the running blip.exe)
	// may be in.
	DeleteFolder(dir, exe string) error
	// UninstallLog is the file a failed uninstall leaves its message in.
	UninstallLog() string
}

// ThisPC is the Windows that Blip is running on.
func ThisPC() System { return thisPC{} }

type thisPC struct{}

func (thisPC) TrayRunning() bool { return trayRunning() }
func (thisPC) StopTray()         { stopTray() }
func (thisPC) StartTray(dir string) error {
	return waitForTray(func() error { return startTray(dir) }, trayRunning, trayStartWait)
}
func (thisPC) LockTray() (func(), error) { return lockTray(prefs.TrayMutex, stopTray, trayWait) }

func (thisPC) HasStartEntry() bool { return prefs.HasStartEntry() }
func (thisPC) HasSaved() bool      { return prefs.HasSaved() }
func (thisPC) HasApp() bool        { return appRegistered() }
func (thisPC) AddApp(dir, version string, now time.Time) (bool, error) {
	return registerApp(dir, version, now)
}
func (thisPC) ClearRegistry() error { return clearRegistry() }

func (thisPC) DeleteFolder(dir, exe string) error { return removeDataDir(dir, exe) }
func (thisPC) UninstallLog() string               { return uninstallLog() }
