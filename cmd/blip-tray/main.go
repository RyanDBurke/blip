// Command blip-tray shows Blip in the Windows taskbar tray.
//
// It's built as a GUI program (-ldflags -H=windowsgui), so it never opens a
// console window. Only one copy runs at a time.
//
// Usage:
//
//	blip-tray            start (or do nothing if already running)
//	blip-tray --quit     ask the running copy to close
//	blip-tray --replace  start once the running copy has exited (used when
//	                     a tray hands over to another copy of itself)
//	blip-tray --winget-check
//	                     the sign-in check: clean up if winget has
//	                     uninstalled Blip, else exit (TODO_0064)
//
// Installed with winget, it runs from a copy in %LOCALAPPDATA%\Blip so
// winget can upgrade and uninstall it (see internal/setup/winget.go).
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/art"
	"github.com/RyanDBurke/blip/internal/logfile"
	"github.com/RyanDBurke/blip/internal/overview"
	"github.com/RyanDBurke/blip/internal/session"
	"github.com/RyanDBurke/blip/internal/setup"
	"github.com/RyanDBurke/blip/internal/tray"
	"github.com/RyanDBurke/blip/internal/win"
)

// version is set at build time by build.ps1 (-ldflags -X main.version=...).
var version = "dev"

// AUDIT_0017: a copy of code or a name in another package; nothing checks they match (see docs/audit.md)

// mutexName is a named lock in this Windows session; whichever copy creates
// it first is the one that runs.
const mutexName = `Local\Blip.Tray`

// AUDIT_0022: about 100 lines doing several jobs; split it up (see docs/audit.md)

func main() {
	logfile.Prefix = "blip-tray " + version
	// A bug that panics on this thread is logged and shown, not lost.
	// (A panic in another goroutine still ends the program unlogged.)
	defer func() {
		if r := recover(); r != nil {
			// AUDIT_0013: panics here are not logged with a stack trace, or not at all (see docs/audit.md)
			fatal(fmt.Errorf("panic: %v", r))
		}
	}()

	replacing := false // started by a tray that's restarting: wait for it to go
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--quit":
			tray.Quit()
			return
		case "--replace":
			replacing = true
		case setup.CheckFlag:
			wingetCheck()
			return
		}
	}

	// Must happen before any window exists. Failure only means blurrier
	// scaling on high-DPI screens, so carry on.
	_ = win.SetPerMonitorDPIAware()

	mutex := takeTurn(replacing)
	if mutex == 0 {
		return // another copy is already running
	}
	defer func() {
		if mutex != 0 {
			windows.CloseHandle(mutex)
		}
	}()

	// Installed with winget? Run from a copy in Blip's home folder, so
	// winget can upgrade and uninstall (TODO_0061; see internal/setup/winget.go).
	// AUDIT_0009: a missing environment variable makes this a relative path (see docs/audit.md)
	home := filepath.Join(os.Getenv("LOCALAPPDATA"), "Blip")
	exe, _ := os.Executable()
	wingetTray := setup.WingetTray()
	var other string // where to hand over to, if anywhere
	// AUDIT_0021: only for portable winget installs, which Blip no longer offers (TODO_0096) (see docs/audit.md)
	switch setup.PlanTrayStart(exe, home, wingetTray) {
	case setup.MoveHome:
		if err := setup.MoveTrayHome(exe, home); err != nil {
			logfile.Printf("copy tray home: %v (running from %s)", err, exe)
		} else {
			other = setup.HomeTray(home)
		}
	case setup.Refresh:
		other = wingetTray
	}
	if other != "" {
		var err error
		if mutex, err = handOver(mutex, other); err == nil {
			return // the other copy runs now
		}
		logfile.Printf("start %s: %v", other, err)
		if mutex == 0 {
			return // something else took over meanwhile
		}
	}
	var uninstalled atomic.Bool // winget uninstalled Blip and its setup was undone
	if wingetTray != "" {
		// When winget upgrades Blip, restart on the new version. When it
		// uninstalls Blip (also while this wasn't running), undo what
		// `blip install` set up (TODO_0062), then close.
		// AUDIT_0013: panics here are not logged with a stack trace, or not at all (see docs/audit.md)
		go setup.WatchTray(wingetTray, 5*time.Second, func(gone bool) {
			if gone {
				cleaned, err := setup.AfterWingetUninstall(wingetTray, time.Now())
				if err != nil {
					logfile.Printf("clean up after winget uninstall: %v", err)
				}
				uninstalled.Store(cleaned)
			} else if err := setup.StartProgram(wingetTray, "--replace"); err != nil {
				logfile.Printf("restart after upgrade: %v", err)
			}
			tray.Quit()
		})
	}

	// Custom art in %LOCALAPPDATA%\Blip\icons replaces the built-in art.
	// Unreadable custom files are skipped and logged.
	sources, err := art.LoadSources(filepath.Join(home, "icons"))
	if sources == nil {
		fatal(err)
	}
	if err != nil {
		logfile.Printf("%v", err)
	}

	// The tray shows every session's status file, kept current as they change.
	sessions := &overview.Reader{Dir: session.Dir()}
	if err := tray.Run(sources, sessions); err != nil {
		fatal(err)
	}
	if uninstalled.Load() {
		// Stop the folder watcher first, or it would recreate the folder.
		sessions.Stop()
		if err := os.RemoveAll(sessions.Dir); err != nil {
			logfile.Printf("delete status files: %v", err)
		}
	}
}

// AUDIT_0021: only for portable winget installs, which Blip no longer offers (TODO_0096) (see docs/audit.md)

// wingetCheck is the sign-in check (TODO_0064; see internal/setup/winget.go):
// if winget has uninstalled Blip, undo `blip install`, as a running tray
// would. It shows nothing.
func wingetCheck() {
	switch setup.PlanCheck(setup.WingetTray()) {
	case setup.CheckForget:
		setup.RemoveCheck()
		return
	case setup.CheckNothing:
		return
	}
	// Gone. Look again in a minute: an upgrade may delete the old files
	// before writing the new ones (as WatchTray waits).
	time.Sleep(time.Minute)
	wingetTray := setup.WingetTray()
	if setup.PlanCheck(wingetTray) != setup.CheckCleanUp {
		return
	}
	// A running tray cleans up itself, and would recreate the status files
	// this deletes; while this holds the lock, none can start.
	mutex := takeTurn(false)
	if mutex == 0 {
		return
	}
	defer windows.CloseHandle(mutex)
	cleaned, err := setup.AfterWingetUninstall(wingetTray, time.Now())
	if err != nil {
		logfile.Printf("sign-in check, clean up after winget uninstall: %v", err)
	}
	if cleaned {
		if err := os.RemoveAll(session.Dir()); err != nil {
			logfile.Printf("sign-in check, delete status files: %v", err)
		}
	}
}

// takeTurn takes the single-instance lock and returns it, or returns 0 if
// another copy holds it. When wait is set (a tray restarting hands over to
// this one), it waits up to 10 seconds for the other copy to exit.
func takeTurn(wait bool) windows.Handle {
	for range 50 {
		h, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(mutexName))
		if err == nil {
			return h
		}
		if h != 0 {
			windows.CloseHandle(h)
		}
		if err != windows.ERROR_ALREADY_EXISTS {
			fatal(fmt.Errorf("create mutex: %w", err))
		}
		if !wait {
			return 0
		}
		time.Sleep(200 * time.Millisecond)
	}
	return 0
}

// handOver lets go of the lock and starts exe to run in this tray's place,
// returning 0. If exe can't start, it returns the error and the lock taken
// back (0 if another copy got it first), so this tray can keep running.
func handOver(mutex windows.Handle, exe string) (windows.Handle, error) {
	windows.CloseHandle(mutex)
	if err := setup.StartProgram(exe, "--replace"); err != nil {
		return takeTurn(false), err
	}
	return 0, nil
}

// fatal logs the error, shows it in a message box (a GUI program has no
// console to print to) and exits.
func fatal(err error) {
	logfile.Printf("couldn't start: %v", err)
	text := windows.StringToUTF16Ptr(fmt.Sprintf("Blip %s couldn't start:\n\n%v\n\nLog: %s",
		version, err, logfile.Path()))
	windows.MessageBox(0, text, windows.StringToUTF16Ptr("Blip"), windows.MB_OK|windows.MB_ICONERROR)
	os.Exit(1)
}
