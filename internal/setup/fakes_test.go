package setup

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// fakeSystem stands in for Windows: it remembers what it was asked to do, in
// order, and can fail at any of it.
type fakeSystem struct {
	root    string // the test's own folder: nothing outside it is deleted
	did     []string
	inPlace func() string // if set, goes with each thing it did

	tray                 bool // Blip is in the tray
	startup, saved, apps bool // what's in the registry

	trayStays                             bool // it doesn't close when asked
	startErr, appErr, deleteErr, clearErr error
}

func (s *fakeSystem) do(what string) {
	if s.inPlace != nil {
		what += " (" + s.inPlace() + ")"
	}
	s.did = append(s.did, what)
}

func (s *fakeSystem) TrayRunning() bool { return s.tray }

func (s *fakeSystem) StopTray() {
	s.do("stop tray")
	s.tray = s.trayStays
}

func (s *fakeSystem) StartTray(string) error {
	s.do("start tray")
	s.tray = s.startErr == nil
	return s.startErr
}

func (s *fakeSystem) LockTray() (func(), error) {
	s.do("lock tray")
	if s.trayStays {
		return nil, errTrayRunning
	}
	s.tray = false
	return func() { s.do("release tray") }, nil
}

func (s *fakeSystem) HasStartEntry() bool { return s.startup }
func (s *fakeSystem) HasSaved() bool      { return s.saved }
func (s *fakeSystem) HasApp() bool        { return s.apps }

func (s *fakeSystem) AddApp(string, string, time.Time) (added bool, err error) {
	s.do("add to Installed apps")
	if s.appErr != nil {
		return false, s.appErr
	}
	added, s.apps = !s.apps, true
	return added, nil
}

func (s *fakeSystem) ClearRegistry() error {
	s.do("clear registry")
	if s.clearErr == nil {
		s.startup, s.saved, s.apps = false, false, false
	}
	return s.clearErr
}

func (s *fakeSystem) DeleteFolder(dir, _ string) error {
	s.do("delete folder")
	if s.deleteErr != nil {
		return s.deleteErr
	}
	if rel, err := filepath.Rel(s.root, dir); err != nil || rel == "." || strings.HasPrefix(rel, "..") || !canDeleteDataDir(dir) {
		return fmt.Errorf("a test tried to delete %s", dir)
	}
	return os.RemoveAll(dir)
}

func (s *fakeSystem) UninstallLog() string { return filepath.Join(s.root, "blip-uninstall.log") }
