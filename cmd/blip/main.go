// Command blip is Blip's console program.
//
// Usage:
//
//	blip hook        called by Claude Code's hooks; reads the event on stdin
//	blip install [--yes]     add Blip's hooks to Claude Code's settings
//	blip uninstall [--yes]   remove everything Blip added
//	blip version     print the version
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/RyanDBurke/blip/internal/hook"
	"github.com/RyanDBurke/blip/internal/logfile"
	"github.com/RyanDBurke/blip/internal/setup"
)

// version is set at build time by build.ps1 (-ldflags -X main.version=...).
var version = "dev"

const usage = `Blip shows the state of your Claude Code sessions in the Windows tray.

Usage:
  blip hook        called by Claude Code's hooks (reads the event on stdin)
  blip install     add Blip's hooks to Claude Code's settings (asks first)
  blip uninstall   remove everything Blip added (asks first)
  --yes            with install or uninstall: don't ask
  blip version     print the version
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}

	switch cmd := os.Args[1]; cmd {
	case "hook":
		runHook()
	case "install", "uninstall":
		runSetup(cmd, os.Args[2:])
	case "version", "--version":
		fmt.Println("blip", version)
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "blip: unknown command %q\n\n%s", cmd, usage)
		os.Exit(2)
	}
}

// runHook handles one Claude Code hook event. Whatever happens, it prints
// nothing and exits 0: some hook output reaches Claude, and a failing hook
// must never disturb a session. Errors go to the log file instead.
func runHook() {
	logfile.Prefix = "blip hook " + version
	defer func() {
		// A bug in Blip must not break Claude Code.
		if r := recover(); r != nil {
			logfile.Printf("panic: %v", r)
		}
		os.Exit(0)
	}()

	if err := hook.Handle(os.Stdin, hook.DefaultDeps()); err != nil {
		logfile.Printf("%v", err)
	}
}

// runSetup runs `blip install` or `blip uninstall`.
func runSetup(cmd string, args []string) {
	yes := false
	for _, a := range args {
		switch a {
		case "--yes", "-y":
			yes = true
		default:
			fmt.Fprintf(os.Stderr, "blip %s: unknown option %q\n\n%s", cmd, a, usage)
			os.Exit(2)
		}
	}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "blip: can't tell where blip.exe is:", err)
		os.Exit(1)
	}
	o := setup.Options{
		Settings: setup.SettingsPath(),
		BlipExe:  exe,
		DataDir:  filepath.Join(os.Getenv("LOCALAPPDATA"), "Blip"),
		Yes:      yes,
		In:       os.Stdin,
		Out:      os.Stdout,
		Now:      time.Now(),
		System:   true,
	}
	run := setup.Install
	if cmd == "uninstall" {
		run = setup.Uninstall
	}
	if err := run(o); err != nil {
		fmt.Fprintf(os.Stderr, "blip %s: %v\n", cmd, err)
		os.Exit(1)
	}
}
