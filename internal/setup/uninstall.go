package setup

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/RyanDBurke/blip/internal/prefs"
)

// Issue #53: important and untested
// Issue #53: about 100 lines doing several jobs; split it up

// Uninstall removes everything Blip added: its hooks, its Start with Windows
// entry, its saved settings and its Installed apps entry; it closes the tray,
// and deletes Blip's folder (DataDir: the programs, status files and log).
// It returns an error unless everything is gone; System.UninstallLog then holds
// the message too.
func Uninstall(o Options) error {
	return withErrorFile(o.System.UninstallLog(), o.Version, o.Now, func() error { return uninstall(o) })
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
	startEntry := o.System.HasStartEntry()
	savedSettings := o.System.HasSaved()
	listed := o.System.HasApp()
	inWSL := o.planWSLUninstall()
	sessions := filepath.Join(o.DataDir, "sessions")
	_, statErr := os.Stat(o.DataDir)
	deleteFolder := statErr == nil && canDeleteDataDir(o.DataDir)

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
	if savedSettings {
		fmt.Fprintf(w, `  - remove its saved settings (HKCU\%s)`+"\n", prefs.Key)
	}
	if listed {
		fmt.Fprintln(w, "  - remove Blip from Settings → Apps → Installed apps")
	}
	fmt.Fprintln(w, "  - close Blip in the tray")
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
	deleteFiles := func() error { return os.RemoveAll(sessions) }
	if deleteFolder {
		deleteFiles = func() error { return o.System.DeleteFolder(o.DataDir, o.BlipExe) }
	}
	left := errors.Join(hooksLeft(winFile(o.Settings), problem), leftInWSL)
	if err := o.removeRest(deleteFiles); err != nil {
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
		fmt.Fprintf(w, "blip.exe itself is in %s; delete that too if you like.\n", dir)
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
