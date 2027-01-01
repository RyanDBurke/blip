package atomicfile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// hold keeps path open, as a program reading it does, so it can't be replaced
// until the returned function is called.
func hold(t *testing.T, path string) (release func()) {
	t.Helper()
	h, err := windows.CreateFile(windows.StringToUTF16Ptr(path), windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return func() { windows.CloseHandle(h) }
}

// check fails the test unless path holds want and is alone in its folder, with
// no temp file left behind.
func check(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Errorf("the file has %q (%v), want %q", got, err, want)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("the folder has %v, want only the file", entries)
	}
}

// It makes the folder and the file, then replaces the file.
func TestWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "folder", "a.json")
	for _, data := range []string{"a longer first version", "second"} {
		if err := Write(path, []byte(data)); err != nil {
			t.Fatal(err)
		}
		check(t, path, data)
	}
}

func TestWriteWaitsForFileInUse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.json")
	if err := Write(path, []byte("old")); err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(100*time.Millisecond, hold(t, path))
	if err := Write(path, []byte("new")); err != nil {
		t.Fatal(err)
	}
	check(t, path, "new")
}

func TestWriteGivesUp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.json")
	if err := Write(path, []byte("old")); err != nil {
		t.Fatal(err)
	}
	release := hold(t, path)
	defer release()
	if err := Write(path, []byte("new")); err == nil {
		t.Error("replaced a file that's in use")
	}
	check(t, path, "old")
}

func TestRetry(t *testing.T) {
	busy := errors.New("in use")
	for _, tt := range []struct {
		name  string
		errs  []error // what each try gives; the last one repeats
		limit time.Duration
		tries int // 0 means more than one
		want  error
	}{
		{"works at once", []error{nil}, time.Minute, 1, nil},
		{"works later", []error{busy, busy, nil}, time.Minute, 3, nil},
		{"missing file", []error{os.ErrNotExist}, time.Minute, 1, os.ErrNotExist},
		{"never works", []error{busy}, 20 * time.Millisecond, 0, busy},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tries := 0
			err := Retry(tt.limit, func() error {
				tries++
				return tt.errs[min(tries, len(tt.errs))-1]
			})
			if err != tt.want || tt.tries > 0 && tries != tt.tries || tt.tries == 0 && tries < 2 {
				t.Errorf("%v after %d tries, want %v after %d", err, tries, tt.want, tt.tries)
			}
		})
	}
}
