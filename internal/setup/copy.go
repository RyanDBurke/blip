package setup

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/win"
)

// Programs are the files `blip install` copies into the install folder.
var Programs = []string{"blip.exe", "blip-tray.exe"}

// installFrom decides where the hooks will run blip.exe from, given where
// this blip.exe is (src) and the install folder (dst, %LOCALAPPDATA%\Blip):
//   - already in dst (e.g. build.ps1 put it there): run it in place;
//   - in a winget package folder: run it in place too, since winget owns
//     those files and replaces them on upgrade, which a copy would miss;
//   - anywhere else (an unzipped download): copy the programs to dst, so the
//     download can be deleted and Blip always lives in the same place.
func installFrom(src, dst string) (copyThem bool) {
	return !samePath(src, dst) && !managedByWinget(src)
}

// AUDIT_0021: only for portable winget installs, which Blip no longer offers (TODO_0096) (see docs/audit.md)

// managedByWinget reports whether dir is in a winget package folder:
// %LOCALAPPDATA%\Microsoft\WinGet\Packages\... or, for machine-wide
// installs, %ProgramFiles%\WinGet\Packages\...
func managedByWinget(dir string) bool {
	return strings.Contains(strings.ToLower(filepath.Clean(dir)+`\`), `\winget\packages\`)
}

// toCopy lists the programs in src that are missing from dst or differ from
// the copy there. Both programs must be in src.
func toCopy(src, dst string) ([]string, error) {
	var names []string
	for _, name := range Programs {
		want, err := os.ReadFile(filepath.Join(src, name))
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%s isn't next to blip.exe in %s: unzip the whole zip and try again", name, src)
		}
		if err != nil {
			return nil, err
		}
		have, err := os.ReadFile(filepath.Join(dst, name))
		if err != nil || !bytes.Equal(have, want) {
			names = append(names, name)
		}
	}
	return names, nil
}

// copyPrograms copies the named programs from src to dst.
func copyPrograms(names []string, src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			return err
		}
		if err := replaceFile(filepath.Join(dst, name), data); err != nil {
			return fmt.Errorf("copy %s to %s: %w", name, dst, err)
		}
	}
	return nil
}

// replaceFile writes data to path, replacing what's there. Windows won't
// overwrite a program that's running (a hook may be running blip.exe right
// now), but it does allow renaming one: so if a plain replace fails, the old
// file is moved aside to path.old, which is deleted now or, if it's still
// running, by the next install.
func replaceFile(path string, data []byte) error {
	tmp := path + ".new"
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		return err
	}
	if os.Rename(tmp, path) == nil {
		os.Remove(path + ".old") // left by an earlier install, if any
		return nil
	}
	old := path + ".old"
	os.Remove(old)
	if err := os.Rename(path, old); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Rename(old, path) // put the old one back
		return err
	}
	os.Remove(old)
	return nil
}

// trayRunning reports whether a blip-tray window exists.
func trayRunning() bool {
	return win.FindWindow(trayClass) != 0
}

// startTray starts blip-tray.exe from dir, detached, so it outlives us.
func startTray(dir string) error {
	return startDetached(HomeTray(dir))
}

// startDetached starts exe with args, detached, so it outlives us.
func startDetached(exe string, args ...string) error {
	cmd := detachedCommand(exe, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// detachedCommand is the command startDetached starts.
func detachedCommand(exe string, args ...string) *exec.Cmd {
	// AUDIT_0001: the tray inherits this folder and keeps it locked; set cmd.Dir (see docs/audit.md)
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe) // not our folder, which the user may want to delete: Windows would keep it locked
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP,
	}
	return cmd
}
