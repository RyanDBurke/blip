// Command blip-tray shows Blip in the Windows taskbar tray.
//
// It's built as a GUI program (-ldflags -H=windowsgui), so it never opens a
// console window. Only one copy runs at a time.
//
// Usage:
//
//	blip-tray          start (or do nothing if already running)
//	blip-tray --quit   ask the running copy to close
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/art"
	"github.com/RyanDBurke/blip/internal/logfile"
	"github.com/RyanDBurke/blip/internal/overview"
	"github.com/RyanDBurke/blip/internal/session"
	"github.com/RyanDBurke/blip/internal/tray"
	"github.com/RyanDBurke/blip/internal/win"
)

// version is set at build time by build.ps1 (-ldflags -X main.version=...).
var version = "dev"

// mutexName is a named lock in this Windows session; whichever copy creates
// it first is the one that runs.
const mutexName = `Local\Blip.Tray`

func main() {
	logfile.Prefix = "blip-tray " + version
	// A bug that panics on this thread is logged and shown, not lost.
	// (A panic in another goroutine still ends the program unlogged.)
	defer func() {
		if r := recover(); r != nil {
			fatal(fmt.Errorf("panic: %v", r))
		}
	}()

	if len(os.Args) > 1 && os.Args[1] == "--quit" {
		tray.Quit()
		return
	}

	// Must happen before any window exists. Failure only means blurrier
	// scaling on high-DPI screens, so carry on.
	_ = win.SetPerMonitorDPIAware()

	mutex, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(mutexName))
	if err == windows.ERROR_ALREADY_EXISTS {
		return // another copy is already running
	}
	if err != nil {
		fatal(fmt.Errorf("create mutex: %w", err))
	}
	defer windows.CloseHandle(mutex)

	// Custom art in %LOCALAPPDATA%\Blip\icons replaces the built-in art.
	// Unreadable custom files are skipped and logged.
	iconsDir := filepath.Join(os.Getenv("LOCALAPPDATA"), "Blip", "icons")
	sources, err := art.LoadSources(iconsDir)
	if sources == nil {
		fatal(err)
	}
	if err != nil {
		logfile.Printf("%v", err)
	}
	icons, err := art.NewIcons(sources, win.SmallIconSize(), art.DefaultRing)
	if err != nil {
		fatal(err)
	}
	defer icons.Destroy()

	// The tray shows every session's status file, kept current as they change.
	if err := tray.Run(icons, &overview.Reader{Dir: session.Dir()}, iconsDir); err != nil {
		fatal(err)
	}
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
