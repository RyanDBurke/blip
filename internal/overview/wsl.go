package overview

import (
	"path/filepath"
	"strings"
	"sync"
	"time"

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
// in the background, each on its own: a WSL distro that's stuck would otherwise
// hold up every session's dot, not just its own title.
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

// appTitleTime is how long after its last event a desktop app session in WSL
// still has its title read, so that one set just after the event is seen.
const appTitleTime = 10 * time.Second

// distroInUse reports whether a session's distro is running for the session.
// Opening a file in a WSL distro starts the distro, and doing so every second
// would keep it running.
//
// The Claude desktop app's sessions there have no wsl.exe to check, so for those
// it goes by when they last did something.
func distroInUse(s session.Status, now time.Time) bool {
	if s.ClaudePID == 0 {
		return s.AppSession != "" && now.Sub(s.Updated).Abs() < appTitleTime
	}
	return session.Running(s)
}

// title returns the title last read from a session's history file ("" at
// first), and starts reading it again for the next call, one read at a time.
//
// It only reads while the distro is surely running anyway (see distroInUse).
func (w *wslTitles) title(path string, s session.Status, crashed func()) string {
	running := distroInUse(s, time.Now())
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
