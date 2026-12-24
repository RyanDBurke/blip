// Package logfile appends Blip's errors to %LOCALAPPDATA%\Blip\blip.log, so
// a bug report can say what went wrong. Only errors are logged: a working
// Blip writes nothing, and `blip hook` opens the file only when it fails.
package logfile

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/home"
)

// maxSize is how big the log may grow before it's moved to blip.log.1
// (replacing an older one), so it never takes more than about 2 MiB.
const maxSize = 1 << 20

// rotateLock is the mutex a program holds while it moves a full log to
// blip.log.1, and rotateWait is how long others wait for it: not long, since
// `blip hook` has to be fast.
const (
	rotateLock = `Local\Blip.Log`
	rotateWait = 200 * time.Millisecond
)

// Prefix names the program on each line, e.g. "blip-tray v0.2.0". Set it
// once at startup.
var Prefix string

// Path is the log file, %LOCALAPPDATA%\Blip\blip.log, or "" if Blip's folder
// can't be found: then nothing is logged.
func Path() string {
	dir, err := home.Dir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "blip.log")
}

// Printf appends one line to the log: the time, Prefix and the message.
// Failures are ignored: logging must never break Blip.
func Printf(format string, args ...any) {
	if path := Path(); path != "" {
		write(path, maxSize, time.Now(), Prefix, fmt.Sprintf(format, args...), "")
	}
}

// Panic logs a recovered panic's value, with its stack trace on the lines
// below. Call it from the deferred function that recovered, while the stack
// still shows where the panic happened.
func Panic(r any) {
	if path := Path(); path != "" {
		write(path, maxSize, time.Now(), Prefix, fmt.Sprintf("panic: %v", r), string(debug.Stack()))
	}
}

// Recover logs a panic in the current goroutine, then calls then (if it isn't
// nil) instead of letting the panic end the program unlogged. Go can only
// recover a panic in the goroutine it happened in, so each one starts with:
//
//	defer logfile.Recover(then)
func Recover(then func()) {
	if r := recover(); r != nil {
		Panic(r)
		if then != nil {
			then()
		}
	}
}

// full reports whether the log at path has reached limit bytes.
func full(path string, limit int64) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Size() >= limit
}

// rotate moves the log at path to path.1, replacing an older one, if it has
// reached limit bytes. Programs take turns and look again once it's their
// turn: another may have just moved it, and moving the new, short log would
// lose the older half. If it can't, the log just grows a little past limit.
func rotate(path string, limit int64) {
	if !full(path, limit) {
		return
	}
	name, err := windows.UTF16PtrFromString(rotateLock)
	if err != nil {
		return
	}
	// If the mutex exists already, this gives an error and a good handle.
	h, _ := windows.CreateMutex(nil, false, name)
	if h == 0 {
		return
	}
	defer windows.CloseHandle(h)
	runtime.LockOSThread() // Windows ties the mutex to a thread
	defer runtime.UnlockOSThread()
	// Abandoned means the last holder exited without unlocking; it's ours now.
	ev, _ := windows.WaitForSingleObject(h, uint32(rotateWait.Milliseconds()))
	if ev != windows.WAIT_OBJECT_0 && ev != windows.WAIT_ABANDONED {
		return
	}
	defer windows.ReleaseMutex(h)
	if full(path, limit) {
		os.Rename(path, path+".1")
	}
}

// write appends one entry to the log at path, first moving the log to path.1
// if it has reached limit bytes. The entry is one line, then detail's lines
// (a stack trace), indented. Several programs may log at once (each hook event
// is its own process); an entry is written in one go, so they don't mix.
func write(path string, limit int64, now time.Time, prefix, msg, detail string) {
	rotate(path, limit)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()

	// One line per message, even for joined errors that contain newlines.
	msg = strings.ReplaceAll(strings.TrimSpace(msg), "\n", "; ")
	line := now.Format("2006-01-02 15:04:05.000") + " "
	if prefix != "" {
		line += prefix + ": "
	}
	line += msg + "\r\n" // a Windows text file
	if detail = strings.TrimSpace(detail); detail != "" {
		for l := range strings.Lines(detail) {
			line += "    " + strings.TrimRight(l, "\r\n") + "\r\n"
		}
	}
	f.WriteString(line)
}
