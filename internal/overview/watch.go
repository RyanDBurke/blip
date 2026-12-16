package overview

import (
	"os"

	"golang.org/x/sys/windows"
)

// Watch calls changed whenever a file in r.Dir is added, removed or rewritten,
// and also about once a second regardless, so nothing is missed (for example
// if the folder doesn't exist yet). It never returns; run it on its own goroutine.
func (r *Reader) Watch(changed func()) {
	dir := r.Dir
	for {
		os.MkdirAll(dir, 0o755)
		h, err := windows.FindFirstChangeNotification(dir, false,
			windows.FILE_NOTIFY_CHANGE_FILE_NAME|windows.FILE_NOTIFY_CHANGE_LAST_WRITE)
		if err != nil {
			windows.SleepEx(1000, false)
			changed()
			continue
		}
		for {
			ev, err := windows.WaitForSingleObject(h, 1000)
			if err != nil {
				break
			}
			changed() // a change, or the 1 s recheck
			if ev == windows.WAIT_OBJECT_0 {
				if windows.FindNextChangeNotification(h) != nil {
					break
				}
			}
		}
		windows.FindCloseChangeNotification(h)
	}
}
