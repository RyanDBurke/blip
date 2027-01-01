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

	"github.com/RyanDBurke/blip/internal/prefs"
	"github.com/RyanDBurke/blip/internal/win"
)

// Options are what `blip install` and `blip uninstall` work with. Tests
// point them at a temporary folder and a fake System.
type Options struct {
	Settings string    // Claude Code's settings.json
	BlipExe  string    // this blip.exe; the hooks run it, or install's copy of it in DataDir
	DataDir  string    // Blip's folder, %LOCALAPPDATA%\Blip: its programs, status files and log
	Yes      bool      // don't ask, just do it (--yes)
	In       io.Reader // where the y/N answer is read from
	Out      io.Writer // where everything is printed
	Now      time.Time // names the backups, and dates the Installed apps entry and the uninstall log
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

// A reporter is told what install or uninstall is doing and has done, a message
// at a time, each ending in a newline. In a terminal it prints them.
type reporter func(text string)

func (r reporter) printf(format string, args ...any) { r(fmt.Sprintf(format, args...)) }

// print is the reporter for a terminal.
func (o Options) print(text string) { fmt.Fprint(o.Out, text) }

// Install copies Blip's programs to the install folder (DataDir) if they're
// running from somewhere else (see installFrom), and adds Blip's hooks to
// Claude Code's settings, in WSL too, after showing exactly what will change and
// asking first (unless Yes).
func Install(o Options) error {
	p, err := planInstall(o, o.print)
	if err != nil {
		return err
	}
	if p.nothing() {
		fmt.Fprintf(o.Out, "Blip is already installed: its hooks are in %s and its programs are up to date. Nothing to do.\n", o.Settings)
		o.addApp(p.blipExe, o.print) // older installs get listed now
		return nil
	}
	p.print(o.Out)
	if !o.confirm(p.question()) {
		fmt.Fprintln(o.Out, "Nothing was changed.")
		return nil
	}
	return p.apply(o.print)
}

// installPlan is what install will do, worked out before the question.
type installPlan struct {
	o       Options
	src     string   // the folder this blip.exe is in
	blipExe string   // the blip.exe the hooks will run
	copies  []string // the programs to copy from src to DataDir
	newer   bool     // they replace ones that are there

	// The change to settings.json on Windows.
	changeHooks   bool
	before, after []byte
	exists        bool   // the file exists
	updating      bool   // it has Blip's hooks already, maybe older ones
	reindented    bool   // the rest of the file is written differently
	backup        string // where it will be backed up; "" if there's no file yet

	inWSL []wslChange
}

// planInstall works out what install will do, and changes nothing. It reports
// what it's waiting for, and anything the user should know.
func planInstall(o Options, report reporter) (installPlan, error) {
	p := installPlan{o: o, src: filepath.Dir(o.BlipExe), blipExe: o.BlipExe}
	var err error
	if installFrom(p.src, o.DataDir) {
		p.blipExe = filepath.Join(o.DataDir, "blip.exe")
		if p.copies, err = toCopy(p.src, o.DataDir); err != nil {
			return installPlan{}, err
		}
		_, statErr := os.Stat(p.blipExe)
		p.newer = statErr == nil
	}

	if p.before, p.exists, err = readSettings(o.Settings); err != nil {
		return installPlan{}, err
	}
	if p.after, err = p.addTo(p.before); err != nil {
		return installPlan{}, fmt.Errorf("can't read %s: %w (nothing was changed)", o.Settings, err)
	}
	p.changeHooks = !p.exists || !bytes.Equal(p.before, p.after)
	if p.exists {
		p.updating = hasBlipHooks(p.before)
		norm, err := Normalize(p.before)
		p.reindented = err == nil && !bytes.Equal(norm, p.before)
		p.backup = BackupPath(o.Settings, o.Now)
	}

	o.checkClaude(report)
	p.inWSL = o.planWSLInstall(p.blipExe, report)
	return p, nil
}

// addTo adds Blip's hooks to the contents of a settings file on Windows.
func (p installPlan) addTo(settings []byte) ([]byte, error) {
	return AddHooks(settings, HookCommand(p.blipExe))
}

// nothing reports whether Blip is installed and up to date already.
func (p installPlan) nothing() bool {
	return !p.changeHooks && len(p.copies) == 0 && len(p.inWSL) == 0
}

func (p installPlan) question() string {
	if p.updating || !p.changeHooks {
		return "Update Blip?"
	}
	return "Install Blip?"
}

// print describes the plan, for the question that follows.
func (p installPlan) print(w io.Writer) {
	if len(p.copies) > 0 {
		verb := "copy"
		if p.newer {
			verb = "update"
		}
		fmt.Fprintf(w, "Blip will %s its programs in %s (%s).\n", verb, p.o.DataDir, strings.Join(p.copies, ", "))
		if p.changeHooks {
			fmt.Fprintln(w)
		}
	}
	if p.changeHooks {
		p.printHooks(w)
	}
	if len(p.copies) > 0 || p.changeHooks {
		fmt.Fprintln(w)
	}
	printWSLInstall(w, p.inWSL)
	fmt.Fprintf(w, "  Blip's programs: %s\n", filepath.Dir(p.blipExe))
	fmt.Fprintf(w, "  Status files:    %s\n", filepath.Join(p.o.DataDir, "sessions"))
	fmt.Fprintln(w, "  Listed in:       Settings → Apps → Installed apps (uninstall from there)")
	fmt.Fprintln(w)
}

// printHooks describes the change to settings.json.
func (p installPlan) printHooks(w io.Writer) {
	if p.updating {
		fmt.Fprintln(w, "Blip will update its hooks in Claude Code's settings.")
	} else {
		fmt.Fprintln(w, "Blip will add hooks to Claude Code's settings, so it can see your sessions.")
	}
	fmt.Fprintln(w)
	fmt.Fprintf(w, "  Settings file:  %s\n", p.o.Settings)
	if p.exists {
		fmt.Fprintf(w, "  Backup first:   %s\n", p.backup)
	} else {
		fmt.Fprintln(w, "  (The file doesn't exist yet; it will be created.)")
	}
	fmt.Fprintf(w, "  Each hook runs: %s %s\n", HookCommand(p.blipExe), strings.Join(hookArgs, " "))
	if p.updating {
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
	if p.reindented {
		fmt.Fprintln(w, "  The rest of the file keeps its settings, but is re-indented (2 spaces).")
	} else if p.exists {
		fmt.Fprintln(w, "  Nothing else in the file changes.")
	}
}

// apply does what the plan says, reporting each step.
func (p installPlan) apply(report reporter) error {
	if len(p.copies) > 0 {
		if err := p.copyPrograms(report); err != nil {
			return err
		}
	}
	if p.changeHooks {
		// Issue #90: if this fails, the error doesn't say the programs were copied
		if err := p.o.addHooks(winFile(p.o.Settings), p.before, p.after, p.backup, p.addTo, report); err != nil {
			return err
		}
	}
	p.o.installWSL(p.inWSL, report)
	if p.changeHooks || len(p.inWSL) > 0 {
		report("Done. The hooks work right away, in sessions that are already open too.\n")
		report("Blip appears in the tray at your next prompt.\n")
	} else {
		report("Done.\n")
	}
	p.o.addApp(p.blipExe, report)
	if len(p.copies) > 0 {
		report.printf("You can delete %s now; Blip runs from %s.\n", p.src, p.o.DataDir)
	}
	report.printf("To undo: %s uninstall\n", p.blipExe)
	return nil
}

// copyPrograms copies the programs to DataDir. A running tray locks its
// program, and an older one should make way for the new copy anyway: so it's
// closed first, and the new one started.
func (p installPlan) copyPrograms(report reporter) error {
	system, dir := p.o.System, p.o.DataDir
	restart := system.TrayRunning()
	oldClosed := true
	if restart {
		system.StopTray()
		oldClosed = !system.TrayRunning()
	}
	// Issue #90: if this fails, the tray stays closed
	if err := copyPrograms(p.copies, p.src, dir); err != nil {
		return fmt.Errorf("%w (Claude Code's settings were not changed)", err)
	}
	report.printf("Copied Blip's programs to %s.\n", dir)
	if !restart {
		return nil
	}
	err := errors.New("the old one didn't close")
	if oldClosed {
		err = system.StartTray(dir)
	}
	if err != nil {
		report.printf("Warning: the new Blip didn't start in the tray: %v.\n", err)
		report.printf("To start it yourself, run %s\n", HomeTray(dir))
	}
	return nil
}

// addApp adds or updates Blip's entry in Installed apps after an install.
// Failing isn't fatal: Blip works without it.
func (o Options) addApp(blipExe string, report reporter) {
	added, err := o.System.AddApp(filepath.Dir(blipExe), o.Version, o.Now)
	switch {
	case err != nil:
		report.printf("Couldn't list Blip in Settings → Apps → Installed apps: %v\n", err)
	case added:
		report("Blip is listed in Settings → Apps → Installed apps; you can uninstall it there.\n")
	}
}

// addHooks writes Blip's hooks to settings.json after the question. shown and
// planned are the file before and after, as the question described them, and
// backup the backup's planned path ("" if there was no file). If the file
// changed while the question was open, change adds the hooks to what's there now.
func (o Options) addHooks(file settingsFile, shown, planned []byte, backup string, change func([]byte) ([]byte, error), report reporter) error {
	latest, err := applyLatest(file, shown, planned, change)
	if err != nil {
		return fmt.Errorf("%w (settings not changed)", err)
	}
	if latest.changed {
		report.printf("%s changed while you were answering; Blip's hooks were added to the new version.\n", file)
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
			report.printf("Backed up the settings to %s.\n", saved)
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
// up to 3 seconds for it to go. Until then its program can't be replaced, and its
// folder watcher may recreate the sessions folder that uninstall is about to
// delete.
func stopTray() {
	hwnd := win.FindWindow(prefs.TrayClass)
	if hwnd == 0 {
		return
	}
	win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
	for i := 0; i < 30 && win.FindWindow(prefs.TrayClass) != 0; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond) // the window goes just before the process ends
}
