// Package setup installs and uninstalls Blip: its programs, Claude Code's hooks
// on Windows and in WSL, and its entry in Installed apps.
package setup

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/RyanDBurke/blip/internal/win"
)

// Issue #60: a copy of code or a name in another package; nothing checks they match

// trayClass must match tray.ClassName: uninstall finds the running tray by it.
const trayClass = "BlipTrayWindow"

// Options are what `blip install` and `blip uninstall` work with. Tests
// point them at a temporary folder and a fake System.
type Options struct {
	Settings string    // Claude Code's settings.json
	BlipExe  string    // the blip.exe the hooks will run
	DataDir  string    // %LOCALAPPDATA%\Blip: status files
	Yes      bool      // don't ask, just do it (--yes)
	In       io.Reader // where the y/N answer is read from
	Out      io.Writer // where everything is printed
	Now      time.Time // names the backup file
	Version  string    // Blip's version, for Installed apps

	// ClaudeVersion finds the installed Claude Code's version, for install to
	// check. Nil means don't check.
	ClaudeVersion func() (string, error)

	// WSL finds and changes Claude Code's settings in WSL distros. Nil means
	// leave WSL alone.
	WSL *WSL

	// System is how install and uninstall reach the tray and the registry, and
	// how uninstall deletes DataDir.
	System System
}

// finishInstall adds or updates Blip's entry in Installed apps after an
// install. Failing isn't fatal: Blip works without it.
func (o Options) finishInstall(blipExe string) {
	added, err := o.System.AddApp(filepath.Dir(blipExe), o.Version, o.Now)
	switch {
	case err != nil:
		fmt.Fprintf(o.Out, "Couldn't list Blip in Settings → Apps → Installed apps: %v\n", err)
	case added:
		fmt.Fprintln(o.Out, "Blip is listed in Settings → Apps → Installed apps; you can uninstall it there.")
	}
}

// Issue #53: about 100 lines doing several jobs; split it up

// Install copies Blip's programs to the install folder (DataDir) if they're
// running from somewhere else (see installFrom), and adds Blip's hooks to
// Claude Code's settings, in WSL too, after showing exactly what will change and
// asking first (unless Yes).
func Install(o Options) error {
	// Where the hooks will run blip.exe from, and what has to be copied there.
	src := filepath.Dir(o.BlipExe)
	blipExe := o.BlipExe
	var copies []string
	if installFrom(src, o.DataDir) {
		blipExe = filepath.Join(o.DataDir, "blip.exe")
		var err error
		if copies, err = toCopy(src, o.DataDir); err != nil {
			return err
		}
	}

	before, exists, err := readSettings(o.Settings)
	if err != nil {
		return err
	}
	command := HookCommand(blipExe)
	after, err := AddHooks(before, command)
	if err != nil {
		return fmt.Errorf("can't read %s: %w (nothing was changed)", o.Settings, err)
	}
	o.checkClaude(o.Out)
	changeHooks := !exists || !bytes.Equal(before, after)
	inWSL := o.planWSLInstall(blipExe)
	if !changeHooks && len(copies) == 0 && len(inWSL) == 0 {
		fmt.Fprintf(o.Out, "Blip is already installed: its hooks are in %s and its programs are up to date. Nothing to do.\n", o.Settings)
		o.finishInstall(blipExe) // older installs get listed now
		return nil
	}

	w := o.Out
	updating := exists && hasBlipHooks(before)
	if len(copies) > 0 {
		verb := "copy"
		if _, err := os.Stat(blipExe); err == nil {
			verb = "update"
		}
		fmt.Fprintf(w, "Blip will %s its programs in %s (%s).\n", verb, o.DataDir, strings.Join(copies, ", "))
		if changeHooks {
			fmt.Fprintln(w)
		}
	}
	backup := ""
	if changeHooks {
		backup = printHookChanges(w, o, before, exists, updating, command)
	}
	if len(copies) > 0 || changeHooks {
		fmt.Fprintln(w)
	}
	printWSLInstall(w, inWSL)
	fmt.Fprintf(w, "  Blip's programs: %s\n", filepath.Dir(blipExe))
	fmt.Fprintf(w, "  Status files:    %s\n", filepath.Join(o.DataDir, "sessions"))
	fmt.Fprintln(w, "  Listed in:       Settings → Apps → Installed apps (uninstall from there)")
	fmt.Fprintln(w)

	question := "Install Blip?"
	if updating || !changeHooks {
		question = "Update Blip?"
	}
	if !o.confirm(question) {
		fmt.Fprintln(w, "Nothing was changed.")
		return nil
	}

	if len(copies) > 0 {
		// A running tray locks its program, and an older one should make way
		// for the new copy anyway: close it, copy, then start the new one.
		restart := o.System.TrayRunning()
		oldClosed := true
		if restart {
			o.System.StopTray()
			oldClosed = !o.System.TrayRunning()
		}
		// Issue #90: if this fails, the tray stays closed
		if err := copyPrograms(copies, src, o.DataDir); err != nil {
			return fmt.Errorf("%w (Claude Code's settings were not changed)", err)
		}
		fmt.Fprintf(w, "Copied Blip's programs to %s.\n", o.DataDir)
		if restart {
			err := errors.New("the old one didn't close")
			if oldClosed {
				err = o.System.StartTray(o.DataDir)
			}
			if err != nil {
				fmt.Fprintf(w, "Warning: the new Blip didn't start in the tray: %v.\n", err)
				fmt.Fprintf(w, "To start it yourself, run %s\n", HomeTray(o.DataDir))
			}
		}
	}
	if changeHooks {
		change := func(b []byte) ([]byte, error) { return AddHooks(b, command) }
		// Issue #90: if this fails, the error doesn't say the programs were copied
		if err := o.addHooks(winFile(o.Settings), before, after, backup, change); err != nil {
			return err
		}
	}
	o.installWSL(inWSL)
	if changeHooks || len(inWSL) > 0 {
		fmt.Fprintln(w, "Done. The hooks work right away, in sessions that are already open too.")
		fmt.Fprintln(w, "Blip appears in the tray at your next prompt.")
	} else {
		fmt.Fprintln(w, "Done.")
	}
	o.finishInstall(blipExe)
	if len(copies) > 0 {
		fmt.Fprintf(w, "You can delete %s now; Blip runs from %s.\n", src, o.DataDir)
	}
	fmt.Fprintf(w, "To undo: %s uninstall\n", blipExe)
	return nil
}

// addHooks writes Blip's hooks to settings.json after the question. shown and
// planned are the file before and after, as the question described them, and
// backup the backup's planned path ("" if there was no file). If the file
// changed while the question was open, change adds the hooks to what's there now.
func (o Options) addHooks(file settingsFile, shown, planned []byte, backup string, change func([]byte) ([]byte, error)) error {
	latest, err := applyLatest(file, shown, planned, change)
	if err != nil {
		return fmt.Errorf("%w (settings not changed)", err)
	}
	if latest.changed {
		fmt.Fprintf(o.Out, "%s changed while you were answering; Blip's hooks were added to the new version.\n", file)
		if latest.exists && bytes.Equal(latest.before, latest.after) {
			return nil // it has them already
		}
	}
	if latest.exists {
		saved, err := file.backUp(o.Now, latest.before)
		if err != nil {
			return fmt.Errorf("back up settings: %w (settings not changed)", err)
		}
		if saved != backup {
			fmt.Fprintf(o.Out, "Backed up the settings to %s.\n", saved)
		}
	}
	if err := file.write(latest.after); err != nil {
		return fmt.Errorf("write %s: %w", file, err)
	}
	return nil
}

// latestSettings is settings.json as applyLatest found it just before writing.
type latestSettings struct {
	before, after []byte // what's there now, and with Blip's change
	exists        bool   // the file exists
	changed       bool   // it isn't what the question described
}

// applyLatest reads the settings file again just before Blip writes it: the
// user may have saved a change while the y/N question was open. If it still
// holds shown (what the question described), the change is planned;
// otherwise change runs again on what's there now.
func applyLatest(file settingsFile, shown, planned []byte, change func([]byte) ([]byte, error)) (latestSettings, error) {
	now, exists, err := file.read()
	if err != nil {
		return latestSettings{}, err
	}
	if bytes.Equal(now, shown) {
		return latestSettings{before: shown, after: planned, exists: exists}, nil
	}
	after, err := change(now)
	if err != nil {
		return latestSettings{}, fmt.Errorf("%s changed while you were answering, and now can't be read: %w", file, err)
	}
	return latestSettings{before: now, after: after, exists: exists, changed: true}, nil
}

// printHookChanges describes the change to settings.json and returns the
// backup file's path ("" if the file doesn't exist yet).
func printHookChanges(w io.Writer, o Options, before []byte, exists, updating bool, command string) (backup string) {
	if updating {
		fmt.Fprintln(w, "Blip will update its hooks in Claude Code's settings.")
	} else {
		fmt.Fprintln(w, "Blip will add hooks to Claude Code's settings, so it can see your sessions.")
	}
	fmt.Fprintln(w)
	fmt.Fprintf(w, "  Settings file:  %s\n", o.Settings)
	if exists {
		backup = BackupPath(o.Settings, o.Now)
		fmt.Fprintf(w, "  Backup first:   %s\n", backup)
	} else {
		fmt.Fprintln(w, "  (The file doesn't exist yet; it will be created.)")
	}
	fmt.Fprintf(w, "  Each hook runs: %s %s\n", command, strings.Join(hookArgs, " "))
	if updating {
		fmt.Fprintln(w, "  Blip's hooks after the update (its old ones are replaced):")
	} else {
		fmt.Fprintln(w, "  Hooks added:")
	}
	for _, h := range Hooks {
		if h.Matcher != "" {
			fmt.Fprintf(w, "    %-18s only for %s\n", h.Event, strings.ReplaceAll(h.Matcher, "|", ", "))
		} else {
			fmt.Fprintf(w, "    %s\n", h.Event)
		}
	}
	if exists {
		if norm, err := Normalize(before); err == nil && !bytes.Equal(norm, before) {
			fmt.Fprintln(w, "  The rest of the file keeps its settings, but is re-indented (2 spaces).")
		} else {
			fmt.Fprintln(w, "  Nothing else in the file changes.")
		}
	}
	return backup
}

// readSettings reads settings.json. A missing file isn't an error.
func readSettings(path string) (data []byte, exists bool, err error) {
	data, err = os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return data, true, nil
}

// hasBlipHooks reports whether removing Blip's hooks would change anything.
func hasBlipHooks(settings []byte) bool {
	without, err1 := RemoveHooks(settings)
	norm, err2 := Normalize(settings)
	return err1 == nil && err2 == nil && !bytes.Equal(without, norm)
}

// confirm asks a y/N question; anything but y or yes (or no answer) is no.
func (o Options) confirm(question string) bool {
	if o.Yes {
		return true
	}
	fmt.Fprintf(o.Out, "%s [y/N] ", question)
	line, _ := bufio.NewReader(o.In).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	return false
}

// stopTray asks the running blip-tray to close, if there is one, and waits
// up to 3 seconds for it to go: until then its folder watcher may recreate
// the sessions folder that uninstall is about to delete.
func stopTray() {
	hwnd := win.FindWindow(trayClass)
	if hwnd == 0 {
		return
	}
	win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
	for i := 0; i < 30 && win.FindWindow(trayClass) != 0; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond) // the window goes just before the process ends
}
