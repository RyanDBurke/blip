package overview

import (
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/RyanDBurke/blip/internal/session"
)

func TestWSLPath(t *testing.T) {
	const history = "/home/dev/.claude/projects/-home-dev-api/x.jsonl"
	tests := []struct{ distro, path, want string }{
		{"Ubuntu", history, `\\wsl.localhost\Ubuntu\home\dev\.claude\projects\-home-dev-api\x.jsonl`},
		{"", `C:\Users\dev\.claude\projects\p\x.jsonl`, ""},
		{"", history, ""},
		{`..\x`, history, ""},
		{"Ubuntu", "", ""},
		{"Ubuntu", "x.jsonl", ""},
	}
	for _, tt := range tests {
		if got := wslPath(session.Status{WSL: tt.distro, TranscriptPath: tt.path}); got != tt.want {
			t.Errorf("%q %q: got %q, want %q", tt.distro, tt.path, got, tt.want)
		}
	}
}

// wslSession is a session in WSL tied to process pid.
func wslSession(id string, pid uint32) session.Status {
	return session.Status{SessionID: id, State: session.Done, WSL: "Ubuntu", ClaudePID: pid,
		TranscriptPath: "/home/dev/.claude/projects/p/" + id + ".jsonl", Cwd: "/home/dev/api", Updated: t0}
}

// titlesOf reads the tray's titles by session ID.
func titlesOf(r *Reader) map[string]string {
	titles := map[string]string{}
	for _, e := range r.Entries() {
		titles[e.ID] = e.Title
	}
	return titles
}

// A stuck distro doesn't hold up the tray, or the other sessions' titles.
func TestWSLTitlesInBackground(t *testing.T) {
	dir := t.TempDir()
	stuck, fine := wslSession("aaaa1111", uint32(os.Getpid())), wslSession("bbbb2222", uint32(os.Getpid()))
	for _, s := range []session.Status{stuck, fine} {
		if err := session.Write(dir, s); err != nil {
			t.Fatal(err)
		}
	}
	release := make(chan struct{})
	var stuckReads atomic.Int32
	r := &Reader{Dir: dir}
	r.wsl.read = func(path string) string {
		if path == wslPath(stuck) {
			stuckReads.Add(1)
			<-release
			return "late title"
		}
		return "my title"
	}
	want := func(id, title string) {
		t.Helper()
		var got string
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			if got = titlesOf(r)[id]; got == title {
				return
			}
		}
		t.Errorf("%s: title %q, want %q", id, got, title)
	}
	want("aaaa1111", "api") // the folder, until there's a title
	want("bbbb2222", "my title")
	if n := stuckReads.Load(); n != 1 {
		t.Errorf("%d reads of the stuck file at once, want 1", n)
	}
	close(release)
	want("aaaa1111", "late title")
}

// The desktop app's sessions in WSL have no process to check, so their files are
// read only just after an event: later, reading could keep the distro running.
func TestDistroInUse(t *testing.T) {
	const app = "local_5b9b88e1-c5c7-4e3a-b80b-b7c48e869f6c"
	tests := []struct {
		name  string
		pid   uint32
		app   string
		after time.Duration // since the last event
		want  bool
	}{
		{"app, just now", 0, app, time.Second, true},
		{"app, a while ago", 0, app, appTitleTime, false},
		{"app, clock set back since", 0, app, -time.Hour, false},
		{"not the app, no wsl.exe", 0, "", time.Second, false},
		{"terminal, quiet for long", uint32(os.Getpid()), "", time.Hour, true},
	}
	for _, tt := range tests {
		s := wslSession("aaaa1111", tt.pid)
		s.AppSession = tt.app
		if got := distroInUse(s, t0.Add(tt.after)); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

// Reading a file in WSL starts its distro, so once a session's wsl.exe has gone,
// or if it was never found, Blip shows what it knows and doesn't touch the file.
func TestWSLTitleOnlyWhileRunning(t *testing.T) {
	r := &Reader{Dir: t.TempDir()}
	var reads atomic.Int32
	r.wsl.read = func(string) string { reads.Add(1); return "my title" }

	s := wslSession("aaaa1111", uint32(os.Getpid()))
	for end := time.Now().Add(5 * time.Second); r.title(s) != "my title" && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond) // let the last read finish
	before := reads.Load()

	gone, unknown := s, s
	gone.ClaudeStarted = t0.Add(-time.Hour) // another program has its process ID now
	unknown.ClaudePID = 0
	for name, s := range map[string]session.Status{"gone": gone, "never found": unknown} {
		if got := r.title(s); got != "my title" {
			t.Errorf("%s: title %q, want the one already known", name, got)
		}
	}
	other := wslSession("bbbb2222", 0)
	if got := r.title(other); got != "api" {
		t.Errorf("nothing known: title %q, want the folder", got)
	}
	time.Sleep(50 * time.Millisecond)
	if n := reads.Load(); n != before {
		t.Errorf("read the file %d more times", n-before)
	}
}
