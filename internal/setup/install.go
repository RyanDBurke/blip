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

	"golang.org/x/sys/windows/registry"

	"github.com/RyanDBurke/blip/internal/win"
)

// AUDIT_0017: a copy of code or a name in another package; nothing checks they match (see docs/audit.md)

// trayClass must match tray.ClassName: uninstall finds the running tray by it.
const trayClass = "BlipTrayWindow"

// Options are what `blip install` and `blip uninstall` work with. Tests
// point them at a temporary folder and leave System off.
type Options struct {
	Settings string    // Claude Code's settings.json
	BlipExe  string    // the blip.exe the hooks will run
	DataDir  string    // %LOCALAPPDATA%\Blip: status files and custom icons
	Yes      bool      // don't ask, just do it (--yes)
	In       io.Reader // where the y/N answer is read from
	Out      io.Writer // where everything is printed
	Now      time.Time // names the backup file
	Version  string    // Blip's version, for Installed apps

	// System lets install and uninstall touch the registry, stop and start
	// the tray, and (uninstall) delete DataDir after blip.exe exits.
	System bool
}

// listsApp reports whether install adds Blip to Installed apps: not for
// winget installs, which winget lists itself.
func (o Options) listsApp(blipExe string) bool {
	return o.System && !managedByWinget(filepath.Dir(blipExe))
}

// finishInstall adds or updates Blip's entry in Installed apps after an
// install. For a winget install it instead removes an older zip install's
// entry, so Blip isn't listed twice, and sets up the sign-in check that
// cleans up after `winget uninstall` (TODO_0064). Failing isn't fatal: Blip
// works without either.
func (o Options) finishInstall(blipExe string) {
	if !o.System {
		return
	}
	// AUDIT_0021: only for portable winget installs, which Blip no longer offers (TODO_0096) (see docs/audit.md)
	if !o.listsApp(blipExe) {
		unregisterApp()
		if err := setUpWinget(filepath.Dir(blipExe), o.DataDir); err != nil {
			fmt.Fprintf(o.Out, "Couldn't set up the clean-up for `winget uninstall`: %v\n", err)
		}
		return
	}
	added, err := registerApp(filepath.Dir(blipExe), o.Version, o.Now)
	switch {
	case err != nil:
		fmt.Fprintf(o.Out, "Couldn't list Blip in Settings → Apps → Installed apps: %v\n", err)
	case added:
		fmt.Fprintln(o.Out, "Blip is listed in Settings → Apps → Installed apps; you can uninstall it there.")
	}
}

// AUDIT_0022: about 100 lines doing several jobs; split it up (see docs/audit.md)

// Install copies Blip's programs to the install folder (DataDir) if they're
// running from somewhere else (see installFrom), and adds Blip's hooks to
// Claude Code's settings, after showing exactly what will change and asking
// first (unless Yes).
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
	changeHooks := !exists || !bytes.Equal(before, after)
	if !changeHooks && len(copies) == 0 {
		fmt.Fprintf(o.Out, "Blip is already installed: its hooks are in %s and its programs are up to date. Nothing to do.\n", o.Settings)
		o.finishInstall(blipExe) // older installs get listed, or the sign-in check, now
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
	fmt.Fprintln(w)
	fmt.Fprintf(w, "  Blip's programs: %s\n", filepath.Dir(blipExe))
	fmt.Fprintf(w, "  Status files:    %s\n", filepath.Join(o.DataDir, "sessions"))
	if o.listsApp(blipExe) {
		fmt.Fprintln(w, "  Listed in:       Settings → Apps → Installed apps (uninstall from there)")
	} else if o.System {
		fmt.Fprintln(w, "  Sign-in check:   after `winget uninstall`, removes the hooks at your next sign-in")
	}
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
		restart := o.System && trayRunning()
		if restart {
			stopTray()
		}
		if err := copyPrograms(copies, src, o.DataDir); err != nil {
			return fmt.Errorf("%w (Claude Code's settings were not changed)", err)
		}
		fmt.Fprintf(w, "Copied Blip's programs to %s.\n", o.DataDir)
		if o.System {
			forgetWinget() // the home tray is now this install's, not winget's copy
		}
		if restart {
			// AUDIT_0014: a tray that cannot start is silently ignored (see docs/audit.md)
			startTray(o.DataDir)
		}
	}
	if changeHooks {
		if backup != "" {
			if err := os.WriteFile(backup, before, 0o600); err != nil {
				return fmt.Errorf("back up settings: %w (settings not changed)", err)
			}
		}
		// AUDIT_0005: writes settings read before the y/N question; later changes are lost (see docs/audit.md)
		if err := WriteSettings(o.Settings, after); err != nil {
			return fmt.Errorf("write %s: %w", o.Settings, err)
		}
		fmt.Fprintln(w, "Done. The hooks work right away, in sessions that are already open too.")
		fmt.Fprintln(w, "Blip appears in the tray at your next prompt.")
	} else {
		fmt.Fprintln(w, "Done.")
	}
	o.finishInstall(blipExe)
	if len(copies) > 0 && !managedByWinget(src) {
		fmt.Fprintf(w, "You can delete %s now; Blip runs from %s.\n", src, o.DataDir)
	}
	fmt.Fprintf(w, "To undo: %s uninstall\n", blipExe)
	return nil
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
	fmt.Fprintf(w, "  Each hook runs: %s\n", command)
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

// AUDIT_0019: important and untested (see docs/audit.md)
// AUDIT_0022: about 100 lines doing several jobs; split it up (see docs/audit.md)

// Uninstall removes everything Blip added: its hooks, its Start with Windows
// entry, its saved settings and its Installed apps entry; it closes the tray,
// and deletes Blip's folder (DataDir: the programs, status files and log)
// once blip.exe has exited. Without System, only the hooks and status files.
func Uninstall(o Options) error {
	before, exists, err := readSettings(o.Settings)
	if err != nil {
		return err
	}
	var after []byte
	if exists {
		// AUDIT_0008: an unreadable settings.json stops the whole uninstall (see docs/audit.md)
		if after, err = RemoveHooks(before); err != nil {
			return fmt.Errorf("can't read %s: %w (nothing was changed)", o.Settings, err)
		}
	}
	hasHooks := exists && hasBlipHooks(before)
	startEntry := o.System && hasStartEntry()
	check := o.System && hasCheck()
	savedSettings := o.System && hasBlipKey()
	listed := o.System && appRegistered()
	sessions := filepath.Join(o.DataDir, "sessions")
	_, statErr := os.Stat(o.DataDir)
	deleteFolder := o.System && statErr == nil && canDeleteDataDir(o.DataDir)

	w := o.Out
	fmt.Fprintln(w, "Blip will:")
	backup := ""
	if hasHooks {
		backup = BackupPath(o.Settings, o.Now)
		fmt.Fprintf(w, "  - remove its hooks from %s\n", o.Settings)
		fmt.Fprintf(w, "    (backup first: %s; nothing else in the file changes)\n", backup)
	} else {
		fmt.Fprintf(w, "  - leave %s alone: it has no Blip hooks\n", o.Settings)
	}
	if startEntry {
		fmt.Fprintln(w, "  - stop Blip starting with Windows")
	}
	if check {
		fmt.Fprintln(w, "  - remove its sign-in check (for `winget uninstall`)")
	}
	if savedSettings {
		fmt.Fprintf(w, `  - remove its saved settings (HKCU\%s)`+"\n", blipKey)
	}
	if listed {
		fmt.Fprintln(w, "  - remove Blip from Settings → Apps → Installed apps")
	}
	if o.System {
		fmt.Fprintln(w, "  - close Blip in the tray")
	}
	if deleteFolder {
		fmt.Fprintf(w, "  - delete its folder, %s, with everything in it\n", o.DataDir)
		fmt.Fprintln(w, "    (its programs, session status files and log)")
	} else {
		fmt.Fprintf(w, "  - delete its session status files (%s)\n", sessions)
	}
	fmt.Fprintln(w)

	if !o.confirm("Uninstall Blip?") {
		fmt.Fprintln(w, "Nothing was changed.")
		return nil
	}
	if hasHooks {
		// AUDIT_0005: writes settings read before the y/N question; later changes are lost (see docs/audit.md)
		if err := writeWithBackup(o.Settings, backup, before, after); err != nil {
			return err
		}
		fmt.Fprintln(w, "Removed Blip's hooks.")
	}
	var errs []error
	if startEntry {
		errs = append(errs, deleteStartEntry())
	}
	if check {
		RemoveCheck()
	}
	if savedSettings {
		// AUDIT_0027: the tray still running can write this key again; close it first (see docs/audit.md)
		errs = append(errs, registry.DeleteKey(registry.CURRENT_USER, blipKey))
	}
	if listed {
		errs = append(errs, unregisterApp())
	}
	if o.System {
		stopTray()
	}
	errs = append(errs, os.RemoveAll(sessions))
	if deleteFolder {
		errs = append(errs, deleteAfterExit(o.DataDir))
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	fmt.Fprintln(w, "Done. Open Claude Code sessions stop reporting to Blip right away.")
	if deleteFolder {
		fmt.Fprintf(w, "%s is deleted as soon as this program closes.\n", o.DataDir)
	} else {
		fmt.Fprintf(w, "To remove the programs too, delete %s\n", o.DataDir)
	}
	if dir := filepath.Dir(o.BlipExe); !strings.EqualFold(filepath.Clean(dir), filepath.Clean(o.DataDir)) {
		if managedByWinget(dir) {
			fmt.Fprintln(w, "To remove the program itself: winget uninstall RyanDBurke.Blip")
		} else {
			fmt.Fprintf(w, "blip.exe itself is in %s; delete that too if you like.\n", dir)
		}
	}
	return nil
}

// writeWithBackup saves before (settings's current contents) to backup, then
// writes after to settings.
func writeWithBackup(settings, backup string, before, after []byte) error {
	if err := os.WriteFile(backup, before, 0o600); err != nil {
		return fmt.Errorf("back up settings: %w (nothing was changed)", err)
	}
	if err := WriteSettings(settings, after); err != nil {
		return fmt.Errorf("write %s: %w", settings, err)
	}
	return nil
}

// removeHooksWithBackup removes Blip's hooks from settings, whose contents
// are before, backing it up first.
func removeHooksWithBackup(settings string, before []byte, now time.Time) error {
	after, err := RemoveHooks(before)
	if err != nil {
		return fmt.Errorf("can't read %s: %w (nothing was changed)", settings, err)
	}
	return writeWithBackup(settings, BackupPath(settings, now), before, after)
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

func hasStartEntry() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(runValue)
	return err == nil
}

func deleteStartEntry() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.DeleteValue(runValue)
}

func hasBlipKey() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, blipKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	k.Close()
	return true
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
