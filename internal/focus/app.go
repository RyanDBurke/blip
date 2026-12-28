package focus

import (
	"fmt"
	"runtime"
	"syscall"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/logfile"
	"github.com/RyanDBurke/blip/internal/session"
)

// AppSession opens a session in the Claude desktop app, given the app's own ID
// for it. All the app's sessions share one window, which is hidden, not gone,
// once the user closes it; the app shows it again.
//
// It works in the background, since Windows may take a moment to start what
// handles the link. If it fails, that's logged; if it panics, that's logged and
// crashed is called.
func AppSession(id string, crashed func()) {
	link := appLink(id)
	if link == "" {
		return
	}
	go func() {
		defer logfile.Recover(crashed)
		if err := open(link); err != nil {
			logfile.Printf("open the Claude app's session: %v", err)
		}
	}()
}

// appLink is the link that opens a session in the desktop app, or "" if id
// can't be one of the app's. The link isn't documented (seen in app version
// 20.3155).
func appLink(id string) string {
	if !session.ValidAppSession(id) {
		return ""
	}
	return "claude://code/continue?session=" + id
}

// open opens a link with the program Windows has for it.
func open(link string) error {
	// Programs that handle links may need COM, which is set up per thread, in
	// the single-threaded apartment that ShellExecute's documentation asks for.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE)
	if err != nil && err != syscall.Errno(windows.S_FALSE) { // S_FALSE: already set up
		return fmt.Errorf("start COM: %w", err)
	}
	defer windows.CoUninitialize()

	file, err := windows.UTF16PtrFromString(link)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, file, nil, nil, windows.SW_SHOWNORMAL)
}
