// Command blip is Blip's console program.
//
// Usage:
//
//	blip hook        called by Claude Code's hooks; reads the event on stdin
//	blip install     add Blip's hooks to Claude Code's settings
//	blip uninstall   remove Blip's hooks
//	blip version     print the version
package main

import (
	"fmt"
	"os"

	"github.com/RyanDBurke/blip/internal/hook"
)

// version is set at build time by build.ps1 (-ldflags -X main.version=...).
var version = "dev"

const usage = `Blip shows the state of your Claude Code sessions in the Windows tray.

Usage:
  blip hook        called by Claude Code's hooks (reads the event on stdin)
  blip install     add Blip's hooks to Claude Code's settings
  blip uninstall   remove Blip's hooks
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
		// TODO027: edit Claude Code's settings.json (with confirmation).
		fmt.Fprintf(os.Stderr, "blip %s isn't implemented yet.\n", cmd)
		os.Exit(1)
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
// must never disturb a session.
func runHook() {
	defer func() {
		recover() // a bug in Blip must not break Claude Code
		os.Exit(0)
	}()

	// TODO045: log errors somewhere instead of dropping them.
	_ = hook.Handle(os.Stdin, hook.DefaultDeps())
}
