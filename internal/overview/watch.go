package overview

import (
	"os"
	"time"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/session"
)

// pruneEvery is how often sessions whose claude.exe is gone are cleaned up.
const pruneEvery = 5 * time.Second

// Watch calls changed whenever a file in r.Dir is added, removed or rewritten,
// and also about once a second regardless, so nothing is missed (for example
// a new title, which is only in the history file, or a folder that doesn't
// exist yet). Every few seconds it also removes sessions whose claude.exe has gone
// away. It runs until Stop; run it on its own goroutine.
func (r *Reader) Watch(changed func()) {
	dir := r.Dir
	lastPrune := time.Time{}
	tick := func() {
		if time.Since(lastPrune) >= pruneEvery {
			session.Prune(dir) // deleting files triggers another change
			lastPrune = time.Now()
		}
		changed()
	}
	for {
		if !r.makeDir() {
			return
		}
		h, err := windows.FindFirstChangeNotification(dir, false,
			windows.FILE_NOTIFY_CHANGE_FILE_NAME|windows.FILE_NOTIFY_CHANGE_LAST_WRITE)
		if err != nil {
			windows.SleepEx(1000, false)
			tick()
			continue
		}
		for {
			ev, err := windows.WaitForSingleObject(h, 1000)
			if err != nil {
				break
			}
			tick() // a change, or the 1 s recheck
			if ev == windows.WAIT_OBJECT_0 {
				if windows.FindNextChangeNotification(h) != nil {
					break
				}
			}
		}
		windows.FindCloseChangeNotification(h)
	}
}

// makeDir creates the folder Watch watches, unless Stop has been called:
// then it reports false.
func (r *Reader) makeDir() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return false
	}
	os.MkdirAll(r.Dir, 0o755)
	return true
}

// Stop makes Watch stop recreating the folder, so it can be deleted (when
// winget has uninstalled Blip). Once Stop returns, Watch won't create it again;
// it returns the next time it would.
func (r *Reader) Stop() {
	r.mu.Lock()
	r.stopped = true
	r.mu.Unlock()
}
