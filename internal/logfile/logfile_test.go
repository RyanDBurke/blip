package logfile

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

var at = time.Date(2026, 12, 17, 14, 30, 5, 123_000_000, time.Local)

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestWrite(t *testing.T) {
	tests := []struct {
		name   string
		prefix string
		msgs   []string
		want   string
	}{
		{
			name:   "one line with prefix",
			prefix: "blip-tray v0.2.0",
			msgs:   []string{"focus session 42: not found"},
			want:   "2026-12-17 14:30:05.123 blip-tray v0.2.0: focus session 42: not found\r\n",
		},
		{
			name: "no prefix",
			msgs: []string{"hello"},
			want: "2026-12-17 14:30:05.123 hello\r\n",
		},
		{
			name:   "appends and keeps joined errors on one line",
			prefix: "blip",
			msgs:   []string{"first", "a\nb\n"},
			want: "2026-12-17 14:30:05.123 blip: first\r\n" +
				"2026-12-17 14:30:05.123 blip: a; b\r\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A folder that doesn't exist yet: write creates it.
			path := filepath.Join(t.TempDir(), "Blip", "blip.log")
			for _, m := range tt.msgs {
				write(path, 1<<20, at, tt.prefix, m, "")
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("log =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

func TestWriteRotates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blip.log")
	const limit = 100

	write(path, limit, at, "", strings.Repeat("x", limit), "") // now over the limit
	write(path, limit, at, "", "new", "")                      // moves the old log to .1

	old, err := os.ReadFile(path + ".1")
	if err != nil {
		t.Fatalf("no rotated log: %v", err)
	}
	if !strings.Contains(string(old), strings.Repeat("x", limit)) {
		t.Errorf("rotated log = %q, want the old entry", old)
	}
	cur, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := "2026-12-17 14:30:05.123 new\r\n"; string(cur) != want {
		t.Errorf("log = %q, want %q", cur, want)
	}

	// Rotating again replaces the older .1.
	write(path, 10, at, "", "third", "")
	if old := readFile(t, path+".1"); strings.Contains(old, "xxx") {
		t.Errorf("second rotation kept the oldest log: %q", old)
	}
}

// Without LOCALAPPDATA the log must not land in the current folder. (This only
// looks at the path, which is then the real log's.)
func TestPathIsNeverRelative(t *testing.T) {
	for _, env := range []string{"", "relative"} {
		t.Setenv("LOCALAPPDATA", env)
		if got := Path(); !filepath.IsAbs(got) {
			t.Errorf("LOCALAPPDATA=%q: Path() = %q, want a full path", env, got)
		}
	}
}

// TestMain lets the test program stand in for one of Blip's: with
// LOGFILE_TEST_PANIC set, a goroutine of it panics.
func TestMain(m *testing.M) {
	if os.Getenv("LOGFILE_TEST_PANIC") != "" {
		go func() {
			defer Recover(func() { os.Exit(7) })
			explode()
		}()
		time.Sleep(10 * time.Second)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func explode() { panic("boom\nbang") }

// A panic in a goroutine is logged with a readable stack, and the program
// decides what happens next.
func TestRecover(t *testing.T) {
	local := t.TempDir()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "LOGFILE_TEST_PANIC=1", "LOCALAPPDATA="+local)
	out, err := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 7 {
		t.Errorf("exit code %d (%v), want 7, from Recover's function\n%s", code, err, out)
	}
	log, err := os.ReadFile(filepath.Join(local, "Blip", "blip.log"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(log), "\r\n"), "\r\n")
	if !strings.HasSuffix(lines[0], " panic: boom; bang") {
		t.Errorf("first line = %q", lines[0])
	}
	found := false
	for _, l := range lines[1:] {
		if !strings.HasPrefix(l, "    ") || strings.Contains(l, "\n") {
			t.Errorf("stack line %q isn't an indented line of its own", l)
		}
		found = found || strings.Contains(l, "logfile.explode")
	}
	if !found {
		t.Errorf("the stack doesn't name the function that panicked:\n%s", log)
	}
}

// holdRotateLock holds the rotation mutex, as another program would, until the
// function it returns is called.
func holdRotateLock(t *testing.T) (release func()) {
	t.Helper()
	runtime.LockOSThread() // so rotate, in another goroutine, is on another thread
	// If the mutex exists already, this gives an error and a good handle.
	h, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(rotateLock))
	if h == 0 {
		t.Fatal(err)
	}
	if ev, err := windows.WaitForSingleObject(h, 5000); ev != windows.WAIT_OBJECT_0 && ev != windows.WAIT_ABANDONED {
		t.Fatalf("take the rotation mutex: %v %v", ev, err)
	}
	return func() {
		windows.ReleaseMutex(h)
		windows.CloseHandle(h)
		runtime.UnlockOSThread()
	}
}

// Two programs find the log full at once. The second must not move the new
// log over the older half the first has just moved.
func TestRotateAtOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blip.log")
	const limit = 100
	put := func(path, s string) {
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put(path, strings.Repeat("x", limit))

	release := holdRotateLock(t) // the first program's turn
	done := make(chan bool)
	go func() { rotate(path, limit); close(done) }()
	time.Sleep(50 * time.Millisecond) // the second has seen the full log
	if err := os.Rename(path, path+".1"); err != nil {
		t.Errorf("the log was moved without waiting for its turn: %v", err)
	}
	put(path, "new")
	release()
	<-done

	if old := readFile(t, path+".1"); len(old) != limit {
		t.Errorf("the older half is now %q", old)
	}
	if cur := readFile(t, path); cur != "new" {
		t.Errorf("log = %q, want %q", cur, "new")
	}
}

// If another program never finishes rotating, the entry is still logged.
func TestWriteWhileRotationIsStuck(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blip.log")
	write(path, 1, at, "", "first", "")
	defer holdRotateLock(t)()
	done := make(chan bool)
	go func() { write(path, 1, at, "", "second", ""); close(done) }()
	<-done
	if log := readFile(t, path); !strings.Contains(log, "first") || !strings.Contains(log, "second") {
		t.Errorf("log = %q, want both entries", log)
	}
}
