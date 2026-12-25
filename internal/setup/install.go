package setup

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"

	"github.com/RyanDBurke/blip/internal/win"
)

// Issue #56: a copy of code or a name in another package; nothing checks they match

// trayClass must match tray.ClassName: uninstall finds the running tray by it.
const trayClass = "BlipTrayWindow"

// Options are what `blip install` and `blip uninstall` work with. Tests
// point them at a temporary folder and leave System off.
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

	// System lets install and uninstall touch the registry, stop and start
	// the tray, and (uninstall) delete DataDir.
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
// cleans up after `winget uninstall`. Failing isn't fatal: Blip
// works without either.
func (o Options) finishInstall(blipExe string) {
	if !o.System {
		return
	}
	// Issue #52: only for portable winget installs, which Blip no longer offers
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
	if len(copies) > 0 || changeHooks {
		fmt.Fprintln(w)
	}
	printWSLInstall(w, inWSL)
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
		oldClosed := true
		if restart {
			stopTray()
			oldClosed = !trayRunning()
		}
		if err := copyPrograms(copies, src, o.DataDir); err != nil {
			return fmt.Errorf("%w (Claude Code's settings were not changed)", err)
		}
		fmt.Fprintf(w, "Copied Blip's programs to %s.\n", o.DataDir)
		if o.System {
			forgetWinget() // the home tray is now this install's, not winget's copy
		}
		if restart {
			err := errors.New("the old one didn't close")
			if oldClosed {
				err = waitForTray(func() error { return startTray(o.DataDir) }, trayRunning, trayStartWait)
			}
			if err != nil {
				fmt.Fprintf(w, "Warning: the new Blip didn't start in the tray: %v.\n", err)
				fmt.Fprintf(w, "To start it yourself, run %s\n", HomeTray(o.DataDir))
			}
		}
	}
	if changeHooks {
		change := func(b []byte) ([]byte, error) { return AddHooks(b, command) }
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
	if len(copies) > 0 && !managedByWinget(src) {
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

// Issue #57: important and untested
// Issue #53: about 100 lines doing several jobs; split it up

// Uninstall removes everything Blip added: its hooks, its Start with Windows
// entry, its saved settings and its Installed apps entry; it closes the tray,
// and deletes Blip's folder (DataDir: the programs, status files and log).
// Without System, only the hooks and status files. It returns an error unless
// everything is gone; with System, uninstallLog then holds the message too.
func Uninstall(o Options) error {
	if !o.System {
		return uninstall(o)
	}
	return withErrorFile(uninstallLog(), o.Version, o.Now, func() error { return uninstall(o) })
}

func uninstall(o Options) error {
	// An unreadable or broken settings.json doesn't stop the rest: at the
	// end, uninstall says which lines to delete by hand (hooksLeft).
	before, exists, readErr := readSettings(o.Settings)
	var after []byte
	var broken error
	if exists {
		after, broken = RemoveHooks(before)
	}
	problem := errors.Join(readErr, broken) // why Blip can't change the file
	hasHooks := problem == nil && exists && hasBlipHooks(before)
	startEntry := o.System && hasStartEntry()
	check := o.System && hasCheck()
	savedSettings := o.System && hasBlipKey()
	listed := o.System && appRegistered()
	inWSL := o.planWSLUninstall()
	sessions := filepath.Join(o.DataDir, "sessions")
	_, statErr := os.Stat(o.DataDir)
	deleteFolder := o.System && statErr == nil && canDeleteDataDir(o.DataDir)

	w := o.Out
	fmt.Fprintln(w, "Blip will:")
	backup := ""
	switch {
	case readErr != nil:
		fmt.Fprintf(w, "  - leave %s alone: it can't be read (%v)\n", o.Settings, readErr)
	case broken != nil:
		fmt.Fprintf(w, "  - leave %s alone: it isn't valid JSON (%v)\n", o.Settings, broken)
		if len(blipLines(before)) > 0 {
			fmt.Fprintln(w, "    (you'll be told which of Blip's lines to delete by hand)")
		}
	case hasHooks:
		backup = BackupPath(o.Settings, o.Now)
		fmt.Fprintf(w, "  - remove its hooks from %s\n", o.Settings)
		fmt.Fprintf(w, "    (backup first: %s; nothing else in the file changes)\n", backup)
	default:
		fmt.Fprintf(w, "  - leave %s alone: it has no Blip hooks\n", o.Settings)
	}
	printWSLUninstall(w, inWSL)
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
		if problem = o.removeHooks(winFile(o.Settings), before, after, backup); errors.Is(problem, errBackup) {
			return problem // nothing was changed yet
		}
	}
	leftInWSL := o.uninstallWSL(inWSL) // before blip.exe, which those hooks run, is deleted
	steps := uninstallSteps{
		closeTray:     func() (func(), error) { return func() {}, nil },
		deleteFiles:   func() error { return os.RemoveAll(sessions) },
		clearRegistry: func() error { return nil },
	}
	if o.System {
		steps.closeTray = func() (func(), error) { return lockTray(TrayMutex, stopTray, trayWait) }
		steps.clearRegistry = clearRegistry
	}
	if deleteFolder {
		steps.deleteFiles = func() error { return removeDataDir(o.DataDir, o.BlipExe) }
	}
	left := errors.Join(hooksLeft(winFile(o.Settings), problem), leftInWSL)
	if err := steps.run(); err != nil {
		return errors.Join(err, left)
	}
	if left != nil {
		fmt.Fprintln(w, "Everything else was removed.")
		return left
	}
	fmt.Fprintln(w, "Done. Open Claude Code sessions stop reporting to Blip right away.")
	if deleteFolder {
		fmt.Fprintf(w, "Deleted %s.\n", o.DataDir)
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

// removeHooks takes Blip's hooks out of settings.json after the question.
// shown and planned are the file before and after, as the question described
// them, and backup the backup's planned path. If the file changed while the
// question was open, the hooks are removed from what's there now. It returns
// why the hooks couldn't be removed, if they couldn't; errBackup means
// nothing was changed.
func (o Options) removeHooks(file settingsFile, shown, planned []byte, backup string) error {
	latest, err := applyLatest(file, shown, planned, RemoveHooks)
	if err != nil {
		return err
	}
	if latest.changed {
		if !hasBlipHooks(latest.before) {
			fmt.Fprintf(o.Out, "%s changed while you were answering, and no longer has Blip's hooks.\n", file)
			return nil
		}
		fmt.Fprintf(o.Out, "%s changed while you were answering; Blip's hooks were removed from the new version.\n", file)
	}
	saved, err := writeWithBackup(file, o.Now, latest.before, latest.after)
	if err != nil {
		return err
	}
	if saved != backup {
		fmt.Fprintf(o.Out, "Backed up the settings to %s.\n", saved)
	}
	fmt.Fprintf(o.Out, "Removed Blip's hooks from %s.\n", file)
	return nil
}

// errBackup is writeWithBackup's error when the backup fails, before
// anything was changed.
var errBackup = errors.New("back up settings")

// writeWithBackup saves before (the file's current contents) as a new backup,
// then writes after to the file. It returns the backup's path.
func writeWithBackup(file settingsFile, now time.Time, before, after []byte) (string, error) {
	backup, err := file.backUp(now, before)
	if err != nil {
		return "", fmt.Errorf("%w: %w (nothing was changed)", errBackup, err)
	}
	if err := file.write(after); err != nil {
		return backup, fmt.Errorf("write %s: %w", file, err)
	}
	return backup, nil
}

// hooksLeft is the error uninstall ends with when it couldn't change
// settings.json (problem says why, nil if it could): it names the lines that
// run Blip, to delete by hand. It's nil if the file has none of Blip's
// hooks, as far as can be seen in a file that isn't valid JSON.
func hooksLeft(file settingsFile, problem error) error {
	if problem == nil {
		return nil
	}
	data, _, err := file.read()
	if err != nil {
		return fmt.Errorf("%s can't be read (%v), so Blip's hooks may still be in it.\n"+
			"Delete any hook that runs blip.exe from it by hand", file, err)
	}
	lines := blipLines(data)
	if len(lines) == 0 {
		return nil
	}
	nums := make([]string, len(lines))
	for i, n := range lines {
		nums[i] = strconv.Itoa(n)
	}
	which := "line " + nums[0] + " by hand, with the { } entry around it"
	if len(nums) > 1 {
		which = "lines " + strings.Join(nums, ", ") + " by hand, with the { } entries around them"
	}
	return fmt.Errorf("%s still has Blip's hooks: Blip couldn't change it (%v).\n"+
		"Delete %s, or fix the file and uninstall again", file, problem, which)
}

// commandValue finds a hook's "command": "..." on one line, and wslValue
// blip.exe's path in the "args" of one in WSL, which is a line of its own or
// has more after it.
var (
	commandValue = regexp.MustCompile(`"command"\s*:\s*"((?:[^"\\]|\\.)*)"`)
	wslValue     = regexp.MustCompile(`"(/(?:[^"\\]|\\.)*)"\s*,`)
)

// blipLines returns the numbers (from 1) of the lines in a settings file
// that have a hook running blip.exe. It works on files that aren't
// valid JSON, line by line, so it doesn't check "args", which is usually on
// a line of its own.
func blipLines(data []byte) []int {
	var lines []int
	for i, line := range strings.Split(string(data), "\n") {
		for _, m := range append(commandValue.FindAllStringSubmatch(line, -1), wslValue.FindAllStringSubmatch(line, -1)...) {
			var cmd string
			if json.Unmarshal([]byte(`"`+m[1]+`"`), &cmd) == nil && isBlipExe(cmd) {
				lines = append(lines, i+1)
				break
			}
		}
	}
	return lines
}

// removeHooksWithBackup removes Blip's hooks from settings, whose contents
// are before, backing it up first.
func removeHooksWithBackup(settings string, before []byte, now time.Time) error {
	after, err := RemoveHooks(before)
	if err != nil {
		return fmt.Errorf("can't read %s: %w (nothing was changed)", settings, err)
	}
	_, err = writeWithBackup(winFile(settings), now, before, after)
	return err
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
