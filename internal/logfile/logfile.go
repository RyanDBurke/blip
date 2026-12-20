// Package logfile appends Blip's errors to %LOCALAPPDATA%\Blip\blip.log, so
// a bug report can say what went wrong. Only errors are logged: a working
// Blip writes nothing, and `blip hook` opens the file only when it fails.
package logfile

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/RyanDBurke/blip/internal/home"
)

// maxSize is how big the log may grow before it's moved to blip.log.1
// (replacing an older one), so it never takes more than about 2 MiB.
const maxSize = 1 << 20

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
		write(path, maxSize, time.Now(), Prefix, fmt.Sprintf(format, args...))
	}
}

// write appends one line to the log at path, first moving the log to
// path.1 if it has reached limit bytes. Several programs may log at once
// (each hook event is its own process); appends don't mix lines, and a
// failed move just means the log grows a little past limit.
func write(path string, limit int64, now time.Time, prefix, msg string) {
	if fi, err := os.Stat(path); err == nil && fi.Size() >= limit {
		// Issue #42: another process may have just rotated it; this then replaces that copy
		os.Rename(path, path+".1") // replaces an older .1
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()

	// One line per entry, even for joined errors that contain newlines.
	msg = strings.ReplaceAll(strings.TrimSpace(msg), "\n", "; ")
	line := now.Format("2006-01-02 15:04:05.000") + " "
	if prefix != "" {
		line += prefix + ": "
	}
	f.WriteString(line + msg + "\r\n") // a Windows text file
}
