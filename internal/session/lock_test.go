package session

import (
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// holdLock takes a session's lock on another goroutine (and so another
// thread, as another blip.exe would) and returns a function that frees it.
func holdLock(t *testing.T, id string) (release func()) {
	t.Helper()
	locked, free, freed := make(chan error), make(chan bool), make(chan bool)
	go func() {
		unlock, err := Lock(id, time.Second)
		locked <- err
		if err != nil {
			return
		}
		<-free
		unlock()
		close(freed)
	}()
	if err := <-locked; err != nil {
		t.Fatal(err)
	}
	return func() { close(free); <-freed }
}

func TestLock(t *testing.T) {
	release := holdLock(t, "lock-test-a")

	if unlock, err := Lock("lock-test-a", 20*time.Millisecond); err == nil {
		unlock()
		t.Error("got a lock someone else holds")
	}
	if unlock, err := Lock("lock-test-b", 0); err != nil {
		t.Errorf("another session's lock blocked this one: %v", err)
	} else {
		unlock()
	}

	// A waiting caller gets it once it's released.
	got := make(chan error)
	go func() {
		unlock, err := Lock("lock-test-a", 10*time.Second)
		if err == nil {
			unlock()
		}
		got <- err
	}()
	release()
	if err := <-got; err != nil {
		t.Errorf("lock after release: %v", err)
	}

	if _, err := Lock("../x", 0); err == nil {
		t.Error("expected an error for a bad session id")
	}
}

// holdFile opens a file, sharing it only as share says, and closes it after d.
func holdFile(t *testing.T, path string, share uint32, d time.Duration) {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, share, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(d, func() { windows.CloseHandle(h) })
}

// Another program having the file open for a moment doesn't lose anything.
func TestFileBrieflyInUse(t *testing.T) {
	const shareRW = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE // as Go opens files
	s := Status{SessionID: "busy", State: Working}
	tests := []struct {
		name  string
		share uint32
		hold  time.Duration
		do    func(dir string) error
	}{
		{"Read", 0, 5 * time.Millisecond, func(dir string) error { _, err := Read(dir, s.SessionID); return err }},
		{"Write", shareRW, 100 * time.Millisecond, func(dir string) error { return Write(dir, s) }},
		{"Remove", shareRW, 100 * time.Millisecond, func(dir string) error { return Remove(dir, s.SessionID) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := Write(dir, s); err != nil {
				t.Fatal(err)
			}
			holdFile(t, Path(dir, s.SessionID), tt.share, tt.hold)
			if err := tt.do(dir); err != nil {
				t.Error(err)
			}
		})
	}
}
