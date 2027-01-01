package setup

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	p := planUninstall(o, o.print)
	p.print(o.Out)
	if !o.confirm("Uninstall Blip?") {
		fmt.Fprintln(o.Out, "Nothing was changed.")
		return nil
	}
	return p.apply(o.print)
}

// uninstallPlan is what uninstall will do, worked out before the question.
type uninstallPlan struct {
	o Options

	// The change to settings.json on Windows. If the file can't be read
	// (readErr) or isn't valid JSON (broken), Blip leaves it alone.
	readErr, broken error
	blipsLines      bool // a broken file has lines of Blip's to delete by hand
	hasHooks        bool // there are hooks to remove
	before, after   []byte
	backup          string // where the file will be backed up

	inWSL []wslChange

	startEntry, savedSettings, listed bool // what's in the registry
	deleteFolder                      bool // DataDir is deleted whole, not only the status files
}

// planUninstall works out what uninstall will do, and changes nothing. It
// reports what it's waiting for. An unreadable or broken settings.json doesn't
// stop the rest: at the end, uninstall says which lines to delete by hand
// (hooksLeft).
func planUninstall(o Options, report reporter) uninstallPlan {
	p := uninstallPlan{o: o, backup: BackupPath(o.Settings, o.Now)}
	var exists bool
	p.before, exists, p.readErr = readSettings(o.Settings)
	if exists {
		p.after, p.broken = RemoveHooks(p.before)
		p.hasHooks = p.broken == nil && hasBlipHooks(p.before)
		p.blipsLines = p.broken != nil && len(blipLines(p.before)) > 0
	}
	p.startEntry = o.System.HasStartEntry()
	p.savedSettings = o.System.HasSaved()
	p.listed = o.System.HasApp()
	p.inWSL = o.planWSLUninstall(report)
	_, err := os.Stat(o.DataDir)
	p.deleteFolder = err == nil && canDeleteDataDir(o.DataDir)
	return p
}

// sessions is the folder with the status files.
func (p uninstallPlan) sessions() string { return filepath.Join(p.o.DataDir, "sessions") }

// print describes the plan, for the question that follows.
func (p uninstallPlan) print(w io.Writer) {
	fmt.Fprintln(w, "Blip will:")
	switch {
	case p.readErr != nil:
		fmt.Fprintf(w, "  - leave %s alone: it can't be read (%v)\n", p.o.Settings, p.readErr)
	case p.broken != nil:
		fmt.Fprintf(w, "  - leave %s alone: it isn't valid JSON (%v)\n", p.o.Settings, p.broken)
		if p.blipsLines {
			fmt.Fprintln(w, "    (you'll be told which of Blip's lines to delete by hand)")
		}
	case p.hasHooks:
		fmt.Fprintf(w, "  - remove its hooks from %s\n", p.o.Settings)
		fmt.Fprintf(w, "    (backup first: %s; nothing else in the file changes)\n", p.backup)
	default:
		fmt.Fprintf(w, "  - leave %s alone: it has no Blip hooks\n", p.o.Settings)
	}
	printWSLUninstall(w, p.inWSL)
	if p.startEntry {
		fmt.Fprintln(w, "  - stop Blip starting with Windows")
	}
	if p.savedSettings {
		fmt.Fprintf(w, `  - remove its saved settings (HKCU\%s)`+"\n", prefs.Key)
	}
	if p.listed {
		fmt.Fprintln(w, "  - remove Blip from Settings → Apps → Installed apps")
	}
	fmt.Fprintln(w, "  - close Blip in the tray")
	if p.deleteFolder {
		fmt.Fprintf(w, "  - delete its folder, %s, with everything in it\n", p.o.DataDir)
		fmt.Fprintln(w, "    (its programs, session status files and log)")
	} else {
		fmt.Fprintf(w, "  - delete its session status files (%s)\n", p.sessions())
	}
	fmt.Fprintln(w)
}

// apply does what the plan says, reporting each step.
func (p uninstallPlan) apply(report reporter) error {
	settings := winFile(p.o.Settings)
	problem := errors.Join(p.readErr, p.broken) // why Blip can't change the file
	if p.hasHooks {
		if problem = p.o.removeHooks(settings, p.before, p.after, p.backup, report); errors.Is(problem, errBackup) {
			return problem // nothing was changed yet
		}
	}
	leftInWSL := p.o.uninstallWSL(p.inWSL, report) // before blip.exe, which those hooks run, is deleted
	left := errors.Join(hooksLeft(settings, problem), leftInWSL)
	if err := p.removeRest(); err != nil {
		return errors.Join(err, left)
	}
	if left != nil {
		report("Everything else was removed.\n")
		return left
	}
	report("Done. Open Claude Code sessions stop reporting to Blip right away.\n")
	if p.deleteFolder {
		report.printf("Deleted %s.\n", p.o.DataDir)
	} else {
		report.printf("To remove the programs too, delete %s\n", p.o.DataDir)
	}
	if dir := filepath.Dir(p.o.BlipExe); !strings.EqualFold(filepath.Clean(dir), filepath.Clean(p.o.DataDir)) {
		report.printf("blip.exe itself is in %s; delete that too if you like.\n", dir)
	}
	return nil
}

// removeRest does what's left of uninstall after the hooks. It closes the tray
// first: while it runs, it can write its settings back and its program can't be
// deleted. If it won't close, nothing else is removed, so the user can try
// again. A failed delete doesn't stop the rest.
func (p uninstallPlan) removeRest() error {
	release, err := p.o.System.LockTray()
	if err != nil {
		return err
	}
	defer release()
	if p.deleteFolder {
		err = p.o.System.DeleteFolder(p.o.DataDir, p.o.BlipExe)
	} else {
		err = os.RemoveAll(p.sessions())
	}
	return errors.Join(err, p.o.System.ClearRegistry())
}

// removeHooks takes Blip's hooks out of settings.json after the question.
// shown and planned are the file before and after, as the question described
// them, and backup the backup's planned path. If the file changed while the
// question was open, the hooks are removed from what's there now. It returns
// why the hooks couldn't be removed, if they couldn't; errBackup means
// nothing was changed.
func (o Options) removeHooks(file settingsFile, shown, planned []byte, backup string, report reporter) error {
	latest, err := applyLatest(file, shown, planned, RemoveHooks)
	if err != nil {
		return err
	}
	if latest.changed {
		if !hasBlipHooks(latest.before) {
			report.printf("%s changed while you were answering, and no longer has Blip's hooks.\n", file)
			return nil
		}
		report.printf("%s changed while you were answering; Blip's hooks were removed from the new version.\n", file)
	}
	saved, err := writeWithBackup(file, o.Now, latest.before, latest.after)
	if err != nil {
		return err
	}
	if saved != backup {
		report.printf("Backed up the settings to %s.\n", saved)
	}
	report.printf("Removed Blip's hooks from %s.\n", file)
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
