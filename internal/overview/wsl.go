package overview

import (
	"path/filepath"
	"strings"
	"sync"

	"github.com/RyanDBurke/blip/internal/logfile"
	"github.com/RyanDBurke/blip/internal/session"
	"github.com/RyanDBurke/blip/internal/transcript"
)

// wslPath is where Windows finds the history file of a session in WSL, or ""
// if the session isn't in WSL.
func wslPath(s session.Status) string {
	if !session.ValidDistro(s.WSL) || !strings.HasPrefix(s.TranscriptPath, "/") {
		return ""
	}
	return `\\wsl.localhost\` + s.WSL + filepath.FromSlash(s.TranscriptPath)
}

// wslTitles holds the titles of sessions in WSL. Their history files are read
// in the background: Entries runs on the tray's thread, and a WSL distro that's
// stuck would freeze the dots.
type wslTitles struct {
	mu    sync.Mutex
	files map[string]*wslTitle     // by path
	read  func(path string) string // for tests; nil reads the file
}

// wslTitle is what's known about one history file.
type wslTitle struct {
	titles  transcript.Titles // only the read that's running uses it
	title   string            // as of the last read
	reading bool
}

// title returns the title last read from a session's history file ("" at
// first), and starts reading it again for the next call, one read at a time.
//
// It only reads while the session's wsl.exe is running: opening a file in a WSL
// distro starts the distro, and doing so every second would keep it running.
func (w *wslTitles) title(path string, s session.Status, crashed func()) string {
	running := s.ClaudePID != 0 && session.Running(s)
	w.mu.Lock()
	defer w.mu.Unlock()
	f := w.files[path]
	if f == nil {
		f = &wslTitle{}
		if w.files == nil {
			w.files = map[string]*wslTitle{}
		}
		w.files[path] = f
	}
	if running && !f.reading {
		f.reading = true
		read := w.read
		if read == nil {
			read = f.titles.Title
		}
		go func() {
			defer logfile.Recover(crashed)
			title := read(path)
			w.mu.Lock()
			defer w.mu.Unlock()
			f.title, f.reading = title, false
		}()
	}
	return f.title
}
