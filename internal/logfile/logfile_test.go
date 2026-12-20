package logfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var at = time.Date(2026, 12, 17, 14, 30, 5, 123_000_000, time.Local)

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
				write(path, 1<<20, at, tt.prefix, m)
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

	write(path, limit, at, "", strings.Repeat("x", limit)) // now over the limit
	write(path, limit, at, "", "new")                      // moves the old log to .1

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
	write(path, 10, at, "", "third")
	old, _ = os.ReadFile(path + ".1")
	if strings.Contains(string(old), "xxx") {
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
