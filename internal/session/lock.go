package session

import (
	"fmt"
	"runtime"
	"time"

	"golang.org/x/sys/windows"
)

// Lock makes this program the only one changing a session's status file until
// unlock is called, so reading the file, comparing and writing it is one step.
// It waits up to wait for whoever holds the lock. If a holder crashes, Windows
// frees the lock. The tray never takes it: it only reads the files, and deletes
// those of sessions that have gone (see Prune).
//
// Windows ties the lock to a thread, so call unlock from the goroutine that
// called Lock.
func Lock(id string, wait time.Duration) (unlock func(), err error) {
	if !ValidID(id) {
		return nil, fmt.Errorf("invalid session id %q", id)
	}
	name, err := windows.UTF16PtrFromString(`Local\Blip.Session.` + id)
	if err != nil {
		return nil, err
	}
	// If the mutex exists already, this gives an error and a good handle.
	h, err := windows.CreateMutex(nil, false, name)
	if h == 0 {
		return nil, fmt.Errorf("lock session %s: %w", id, err)
	}
	runtime.LockOSThread()
	ev, err := windows.WaitForSingleObject(h, uint32(wait.Milliseconds()))
	// Abandoned means the last holder exited without unlocking; it's ours now.
	if ev != windows.WAIT_OBJECT_0 && ev != windows.WAIT_ABANDONED {
		runtime.UnlockOSThread()
		windows.CloseHandle(h)
		if err == nil {
			err = fmt.Errorf("still taken after %v", wait)
		}
		return nil, fmt.Errorf("lock session %s: %w", id, err)
	}
	return func() {
		windows.ReleaseMutex(h)
		windows.CloseHandle(h)
		runtime.UnlockOSThread()
	}, nil
}
