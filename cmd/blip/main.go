// Command blip is Blip's console program.
//
// Usage:
//
//	blip hook        called by Claude Code's hooks; reads the event on stdin
//	blip install [--yes]     copy Blip to %LOCALAPPDATA%\Blip, add its hooks
//	blip uninstall [--yes]   remove everything Blip added, and its folder
//	blip version     print the version
//
// Double-clicked in File Explorer (no arguments, a console window of its
// own), it runs install and waits for Enter before the window closes. Run
// from Settings → Apps → Installed apps, uninstall waits for Enter too.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/RyanDBurke/blip/internal/home"
	"github.com/RyanDBurke/blip/internal/hook"
	"github.com/RyanDBurke/blip/internal/logfile"
	"github.com/RyanDBurke/blip/internal/setup"
	"github.com/RyanDBurke/blip/internal/win"
)

// version is set at build time by build.ps1 (-ldflags -X main.version=...).
var version = "dev"

const usage = `Blip shows the state of your Claude Code sessions in the Windows tray.

Usage:
  blip hook        called by Claude Code's hooks (reads the event on stdin)
  blip install     install Blip and add its hooks to Claude Code (asks first)
  blip uninstall   remove everything Blip added, and its folder (asks first)
  --yes            with install or uninstall: don't ask
  blip version     print the version

Double-clicking blip.exe in File Explorer also installs Blip.
`

func main() {
	if len(os.Args) < 2 {
		if win.OwnConsole() {
			doubleClicked()
		}
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}

	switch cmd := os.Args[1]; cmd {
	case "hook":
		runHook()
	case "install", "uninstall":
		os.Exit(runSetup(cmd, os.Args[2:]))
	case "version", "--version":
		fmt.Println("blip", version)
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "blip: unknown command %q\n\n%s", cmd, usage)
		os.Exit(2)
	}
}

// Issue #57: important and untested

// runHook handles one Claude Code hook event. Whatever happens, it prints
// nothing and exits 0: some hook output reaches Claude, and a failing hook
// must never disturb a session. Errors go to the log file instead.
func runHook() {
	logfile.Prefix = "blip hook " + version
	defer func() {
		// A bug in Blip must not break Claude Code.
		if r := recover(); r != nil {
			// Issue #42: panics here are not logged with a stack trace, or not at all
			logfile.Printf("panic: %v", r)
		}
		os.Exit(0)
	}()

	deps, err := hook.DefaultDeps()
	if err == nil {
		err = hook.Handle(os.Stdin, deps)
	}
	if err != nil {
		logfile.Printf("%v", err)
	}
}

// doubleClicked runs when blip.exe is opened from File Explorer: Windows
// gave it a console window that closes as soon as it exits. It installs
// Blip, then waits for Enter so the result can be read.
func doubleClicked() {
	fmt.Printf("Blip %s\n\n", version)
	code := runSetup("install", nil)
	waitForEnter()
	os.Exit(code)
}

// runSetup runs `blip install` or `blip uninstall` and returns the exit code.
func runSetup(cmd string, args []string) int {
	yes := false
	for _, a := range args {
		switch a {
		case "--yes", "-y":
			yes = true
		default:
			fmt.Fprintf(os.Stderr, "blip %s: unknown option %q\n\n%s", cmd, a, usage)
			return 2
		}
	}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "blip: can't tell where blip.exe is:", err)
		return 1
	}
	run := setup.Install
	if cmd == "uninstall" {
		run = setup.Uninstall
	}
	code := 0
	dataDir, settings, err := findFolders()
	if err == nil {
		err = run(setup.Options{
			Settings: settings,
			BlipExe:  exe,
			DataDir:  dataDir,
			Yes:      yes,
			In:       os.Stdin,
			Out:      os.Stdout,
			Now:      time.Now(),
			Version:  version,
			System:   true,
		})
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "blip %s: %v\n", cmd, err)
		code = 1
	}
	// Uninstall from Settings → Apps → Installed apps opens blip.exe in a
	// console window of its own, which would close before the result could
	// be read. (Not with --yes: something may be running it unattended.)
	if cmd == "uninstall" && !yes && win.OwnConsole() {
		waitForEnter()
	}
	return code
}

// noFolder is what to do when a folder can't be found: the variable to set and
// an example of its value.
const noFolder = `%w
Nothing was changed.

To fix it, sign out of Windows and back in, then try again. If that doesn't help,
set %s yourself in PowerShell, then run this again from the same window:
  $env:%[2]s = "%s"`

// findFolders finds Blip's folder and Claude Code's settings.json. Its error
// says how to fix it.
func findFolders() (dataDir, settings string, err error) {
	if dataDir, err = home.Dir(); err != nil {
		return "", "", fmt.Errorf(noFolder, err, "LOCALAPPDATA", `C:\Users\<you>\AppData\Local`)
	}
	if settings, err = setup.SettingsPath(); err != nil {
		return "", "", fmt.Errorf(noFolder+"\n(Or set CLAUDE_CONFIG_DIR to the folder Claude Code's settings.json is in.)",
			err, "USERPROFILE", `C:\Users\<you>`)
	}
	return dataDir, settings, nil
}

// waitForEnter keeps a console window of blip.exe's own open until Enter.
func waitForEnter() {
	fmt.Print("\nPress Enter to close this window.")
	bufio.NewReader(os.Stdin).ReadString('\n')
}
