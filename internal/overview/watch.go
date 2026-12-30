package overview

import (
	"os"
	"time"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/session"
)

const (
	// pruneEvery is how often sessions whose claude.exe is gone are cleaned up.
	pruneEvery = 5 * time.Second

	// recheck is how often the sessions are read when no file changes.
	recheck = time.Second

	// One event changes the folder several times within a few milliseconds: its
	// status file is written under another name, then renamed. So after a change,
	// Watch waits until there's been none for quiet, but no longer than quietLimit
	// in all, and then reads once.
	quiet      = 20 * time.Millisecond
	quietLimit = 100 * time.Millisecond
)

// Watch reads every session and calls changed with them: at once, whenever a
// file in r.Dir is added, removed or rewritten, and also about once a second
// regardless, so nothing is missed (for example a new title, which is only in the
// history file, or a folder that doesn't exist yet). Every few seconds it also
// removes sessions whose claude.exe has gone away. It never returns; run it on
// its own goroutine, since a slow disk can hold it up.
func (r *Reader) Watch(changed func([]Entry)) {
	r.watch(nil, recheck, changed)
}

// watch is Watch, until stop is closed and something changes or recheck passes.
func (r *Reader) watch(stop <-chan struct{}, recheck time.Duration, changed func([]Entry)) {
	lastPrune := time.Time{}
	read := func() {
		if time.Since(lastPrune) >= pruneEvery {
			session.Prune(r.Dir) // deleting files triggers another change
			lastPrune = time.Now()
		}
		changed(r.Entries())
	}
	for {
		os.MkdirAll(r.Dir, 0o755)
		h, err := windows.FindFirstChangeNotification(r.Dir, false,
			windows.FILE_NOTIFY_CHANGE_FILE_NAME|windows.FILE_NOTIFY_CHANGE_LAST_WRITE)
		// Only now, so that a change made while reading is noticed.
		read()
		if err != nil {
			windows.SleepEx(uint32(recheck.Milliseconds()), false)
			continue
		}
		wait := func(d time.Duration) (bool, error) {
			ev, err := windows.WaitForSingleObject(h, uint32(d.Milliseconds()))
			return ev == windows.WAIT_OBJECT_0, err
		}
		listen := func() error { return windows.FindNextChangeNotification(h) }
		for {
			change, err := wait(recheck)
			select {
			case <-stop:
				windows.FindCloseChangeNotification(h)
				return
			default:
			}
			if err == nil && change {
				err = settle(listen, wait, time.Now)
			}
			if err != nil {
				break // start again
			}
			read()
		}
		windows.FindCloseChangeNotification(h)
	}
}

// settle returns once the changes that come together with one just noticed are
// over. listen has Windows report the next change, and wait waits for it that
// long. Windows remembers a change made after listen, or one that wait has just
// reported, so the next wait notices it.
func settle(listen func() error, wait func(time.Duration) (bool, error), now func() time.Time) error {
	for end := now().Add(quietLimit); ; {
		if err := listen(); err != nil {
			return err
		}
		change, err := wait(quiet)
		if err != nil || !change || !now().Before(end) {
			return err
		}
	}
}
