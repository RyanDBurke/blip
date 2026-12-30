// Command blip-tray shows Blip in the Windows taskbar tray.
//
// It's built as a GUI program (-ldflags -H=windowsgui), so it never opens a
// console window. Only one copy runs at a time.
//
// Usage:
//
//	blip-tray         start (or do nothing if already running)
//	blip-tray --quit  ask the running copy to close
package main

import (
	"fmt"
	"os"
	"runtime"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/logfile"
	"github.com/RyanDBurke/blip/internal/overview"
	"github.com/RyanDBurke/blip/internal/session"
	"github.com/RyanDBurke/blip/internal/setup"
	"github.com/RyanDBurke/blip/internal/tray"
	"github.com/RyanDBurke/blip/internal/win"
)

// version is set at build time by build.ps1 (-ldflags -X main.version=...).
var version = "dev"

// Issue #53: about 100 lines doing several jobs; split it up

func main() {
	logfile.Prefix = "blip-tray " + version
	// The crash message must open on the window's thread, or nothing would
	// answer a request to close Blip meanwhile. (Run's own lock ends when
	// it panics.)
	runtime.LockOSThread()
	// A bug that panics on this thread is logged and shown, not lost. Other
	// goroutines use logfile.Recover.
	var icons *tray.Tray
	defer func() {
		if r := recover(); r != nil {
			logfile.Panic(r)
			if icons != nil {
				icons.Abandon()
			}
			exitWith(fmt.Sprintf("Blip %s crashed:\n\n%v", version, r))
		}
	}()

	if len(os.Args) > 1 && os.Args[1] == "--quit" {
		tray.Quit()
		return
	}

	// Must happen before any window exists. Failure only means blurrier
	// scaling on high-DPI screens, so carry on.
	_ = win.SetPerMonitorDPIAware()

	mutex := takeTurn()
	if mutex == 0 {
		return // another copy is already running
	}
	defer windows.CloseHandle(mutex)

	sessionsDir, err := session.Dir()
	if err != nil {
		fatal(err)
	}

	// The tray shows every session's status file, kept current as they change.
	sessions := &overview.Reader{Dir: sessionsDir, Crashed: tray.Crash}
	icons = tray.New(sessions)
	if err := icons.Run(); err != nil {
		fatal(err)
	}
}

// takeTurn takes the single-instance lock and returns it, or returns 0 if
// another copy holds it.
func takeTurn() windows.Handle {
	h, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(setup.TrayMutex))
	if err == nil {
		return h
	}
	// ERROR_ALREADY_EXISTS still gives a handle.
	if h != 0 {
		windows.CloseHandle(h)
	}
	if err != windows.ERROR_ALREADY_EXISTS {
		fatal(fmt.Errorf("create mutex: %w", err))
	}
	return 0
}

// fatal logs an error that keeps the tray from starting, shows it and exits.
func fatal(err error) {
	logfile.Printf("couldn't start: %v", err)
	exitWith(fmt.Sprintf("Blip %s couldn't start:\n\n%v", version, err))
}

// exitWith shows text and where the log is in a message box (a GUI program has
// no console to print to), then exits.
func exitWith(text string) {
	if path := logfile.Path(); path != "" {
		text += "\n\nLog: " + path
	}
	windows.MessageBox(0, windows.StringToUTF16Ptr(text), windows.StringToUTF16Ptr("Blip"), windows.MB_OK|windows.MB_ICONERROR)
	os.Exit(1)
}
