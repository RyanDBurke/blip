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

	// System lets uninstall touch the registry and stop the running tray.
	System bool
}

// Install adds Blip's hooks to Claude Code's settings, after showing exactly
// what will change and asking first (unless Yes).
func Install(o Options) error {
	before, exists, err := readSettings(o.Settings)
	if err != nil {
		return err
	}
	command := HookCommand(o.BlipExe)
	after, err := AddHooks(before, command)
	if err != nil {
		return fmt.Errorf("can't read %s: %w (nothing was changed)", o.Settings, err)
	}
	if exists && bytes.Equal(before, after) {
		fmt.Fprintf(o.Out, "Blip's hooks are already in %s. Nothing to do.\n", o.Settings)
		return nil
	}

	w := o.Out
	updating := exists && hasBlipHooks(before)
	if updating {
		fmt.Fprintln(w, "Blip will update its hooks in Claude Code's settings.")
	} else {
		fmt.Fprintln(w, "Blip will add hooks to Claude Code's settings, so it can see your sessions.")
	}
	fmt.Fprintln(w)
	fmt.Fprintf(w, "  Settings file:  %s\n", o.Settings)
	backup := ""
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
	fmt.Fprintln(w)
	fmt.Fprintf(w, "  Blip's programs: %s\n", filepath.Dir(o.BlipExe))
	fmt.Fprintf(w, "  Status files:    %s\n", filepath.Join(o.DataDir, "sessions"))
	fmt.Fprintln(w)

	question := "Add Blip's hooks?"
	if updating {
		question = "Update Blip's hooks?"
	}
	if !o.confirm(question) {
		fmt.Fprintln(w, "Nothing was changed.")
		return nil
	}
	if backup != "" {
		if err := os.WriteFile(backup, before, 0o600); err != nil {
			return fmt.Errorf("back up settings: %w (nothing was changed)", err)
		}
	}
	if err := WriteSettings(o.Settings, after); err != nil {
		return fmt.Errorf("write %s: %w", o.Settings, err)
	}
	fmt.Fprintln(w, "Done. The hooks work right away, in sessions that are already open too.")
	fmt.Fprintln(w, "Blip appears in the tray at your next prompt. To undo: blip uninstall")
	return nil
}

// Uninstall removes everything Blip added: its hooks, its Start with Windows
// entry and its saved settings, and stops the tray and clears its status
// files. Its programs and custom icons stay; it says how to remove those.
func Uninstall(o Options) error {
	before, exists, err := readSettings(o.Settings)
	if err != nil {
		return err
	}
	var after []byte
	if exists {
		if after, err = RemoveHooks(before); err != nil {
			return fmt.Errorf("can't read %s: %w (nothing was changed)", o.Settings, err)
		}
	}
	hasHooks := exists && hasBlipHooks(before)
	startEntry := o.System && hasStartEntry()
	savedSettings := o.System && hasBlipKey()
	sessions := filepath.Join(o.DataDir, "sessions")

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
	if savedSettings {
		fmt.Fprintf(w, `  - remove its saved settings (HKCU\%s)`+"\n", blipKey)
	}
	if o.System {
		fmt.Fprintln(w, "  - close Blip in the tray")
	}
	fmt.Fprintf(w, "  - delete its session status files (%s)\n", sessions)
	fmt.Fprintln(w)

	if !o.confirm("Uninstall Blip?") {
		fmt.Fprintln(w, "Nothing was changed.")
		return nil
	}
	if hasHooks {
		if err := os.WriteFile(backup, before, 0o600); err != nil {
			return fmt.Errorf("back up settings: %w (nothing was changed)", err)
		}
		if err := WriteSettings(o.Settings, after); err != nil {
			return fmt.Errorf("write %s: %w", o.Settings, err)
		}
		fmt.Fprintln(w, "Removed Blip's hooks.")
	}
	var errs []error
	if startEntry {
		errs = append(errs, deleteStartEntry())
	}
	if savedSettings {
		errs = append(errs, registry.DeleteKey(registry.CURRENT_USER, blipKey))
	}
	if o.System {
		stopTray()
	}
	errs = append(errs, os.RemoveAll(sessions))
	if err := errors.Join(errs...); err != nil {
		return err
	}
	fmt.Fprintln(w, "Done. Open Claude Code sessions stop reporting to Blip right away.")
	fmt.Fprintf(w, "To remove the programs and any custom icons too, delete %s\n", o.DataDir)
	if dir := filepath.Dir(o.BlipExe); !strings.EqualFold(filepath.Clean(dir), filepath.Clean(o.DataDir)) {
		fmt.Fprintf(w, "and %s (where blip.exe is).\n", dir)
	}
	return nil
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
