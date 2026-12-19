package setup

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// makeDataDir makes a folder named Blip with a file and a subfolder in it.
func makeDataDir(t *testing.T) string {
	t.Helper()
	t.Chdir(t.TempDir()) // deleteFolder changes the current folder; this puts it back
	dir := filepath.Join(t.TempDir(), "Blip")
	if err := os.MkdirAll(filepath.Join(dir, "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "sessions", "x.json"))
	writeFile(t, filepath.Join(dir, "held.txt"))
	return dir
}

func writeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// hold keeps path in use, so it can't be deleted, until the returned function is
// called. share is what others may still do with it: a terminal open in a folder
// lets them read and write there.
func hold(t *testing.T, path string, share uint32) (release func()) {
	t.Helper()
	h, err := windows.CreateFile(windows.StringToUTF16Ptr(path), windows.GENERIC_READ, share, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		t.Fatal(err)
	}
	return func() { windows.CloseHandle(h) }
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestDeleteFolderRetries(t *testing.T) {
	dir := makeDataDir(t)
	release := hold(t, filepath.Join(dir, "held.txt"), 0)
	time.AfterFunc(500*time.Millisecond, release)
	if err := deleteFolder(dir, 10*time.Second); err != nil {
		t.Fatal(err)
	}
	if exists(dir) {
		t.Error("the folder is still there")
	}
}

func TestDeleteFolderSaysWhatIsInUse(t *testing.T) {
	tests := []struct {
		name, held string // held is in the folder; "" is the folder itself
		want       []string
	}{
		{"file", "held.txt", []string{"held.txt is being used by another program", "Close that program"}},
		{"folder", "", []string{"such as a terminal", "Close that program"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := makeDataDir(t)
			defer hold(t, filepath.Join(dir, tt.held), windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE)()
			err := deleteFolder(dir, 200*time.Millisecond)
			if err == nil {
				t.Fatal("no error")
			}
			for _, want := range append(tt.want, dir) {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the error doesn't say %q:\n%v", want, err)
				}
			}
			if exists(filepath.Join(dir, "sessions")) {
				t.Error("the rest of the folder wasn't deleted")
			}
		})
	}
}

func TestDeleteFolderDoesNotFollowLinks(t *testing.T) {
	dir := makeDataDir(t)
	target := t.TempDir()
	writeFile(t, filepath.Join(target, "keep.txt"))
	// A junction: unlike a symbolic link, making one needs no admin rights.
	if out, err := exec.Command("cmd.exe", "/c", "mklink", "/J", filepath.Join(dir, "link"), target).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v\n%s", err, out)
	}
	if err := deleteFolder(dir, time.Second); err != nil {
		t.Fatal(err)
	}
	if exists(dir) || !exists(filepath.Join(target, "keep.txt")) {
		t.Errorf("folder left: %v; the link's target kept: %v", exists(dir), exists(filepath.Join(target, "keep.txt")))
	}
}

func TestDeleteOnlyBlipsOwn(t *testing.T) {
	other := t.TempDir() // not named Blip
	if deleteFolder(other, 0) == nil || removeDataDir(other, filepath.Join(other, "blip.exe")) == nil || !exists(other) {
		t.Error("deleted a folder that isn't Blip's")
	}
	for _, file := range []string{
		filepath.Join(other, "blip.exe"),
		filepath.Join(other, asidePrefix+"1.txt"),
		asidePrefix + "1.exe", // not a full path
	} {
		if deleteAfterExit(file) == nil {
			t.Errorf("deleteAfterExit(%q) didn't refuse", file)
		}
	}
}

func TestLockTray(t *testing.T) {
	name := fmt.Sprintf(`Local\Blip.Test.%d`, os.Getpid())
	tray, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(name))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lockTray(name, func() {}, 200*time.Millisecond); !errors.Is(err, errTrayRunning) {
		t.Errorf("with a tray that won't close: %v", err)
	}

	// A tray that closes when asked.
	asked := false
	release, err := lockTray(name, func() {
		if !asked {
			asked = true
			windows.CloseHandle(tray)
		}
	}, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	taken := func() bool {
		h, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(name))
		windows.CloseHandle(h)
		return err == windows.ERROR_ALREADY_EXISTS
	}
	if !taken() {
		t.Error("another tray could start while the lock is held")
	}
	release()
	if taken() {
		t.Error("the lock is still held after release")
	}
}

// TestHelperWait isn't a test: TestMoveAside runs a copy of this program with
// it, as a stand-in for the running blip.exe.
func TestHelperWait(t *testing.T) {
	if os.Getenv("BLIP_TEST_WAIT") == "" {
		t.Skip("only run by TestMoveAside")
	}
	os.Stdout.WriteString("running\n")
	io.Copy(io.Discard, os.Stdin) // until the test closes it
}

func TestMoveAside(t *testing.T) {
	dir := makeDataDir(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "blip.exe")
	if err := os.WriteFile(exe, program, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestHelperWait$")
	cmd.Env = append(os.Environ(), "BLIP_TEST_WAIT=1")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		stdin.Close()
		cmd.Wait()
	}()
	if _, err := io.ReadFull(stdout, make([]byte, len("running"))); err != nil {
		t.Fatal(err)
	}

	if deleteFolder(dir, 0) == nil {
		t.Fatal("Windows deleted a running program; this test proves nothing")
	}
	// The first folder doesn't exist, as if %TEMP% couldn't be used.
	second := t.TempDir()
	moved, err := moveAside(exe, filepath.Join(second, "missing"), second)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(moved) != second || !exists(moved) {
		t.Errorf("moved to %s", moved)
	}
	if err := deleteFolder(dir, time.Second); err != nil {
		t.Errorf("with the program moved out: %v", err)
	}
}

func TestUninstallSteps(t *testing.T) {
	failed := errors.New("failed")
	tests := []struct {
		name            string
		trayErr, delErr error
		want            []string
	}{
		{"all well", nil, nil, []string{"close tray", "delete files", "clear registry", "release"}},
		{"tray won't close", failed, nil, []string{"close tray"}},
		{"folder in use", nil, failed, []string{"close tray", "delete files", "clear registry", "release"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var did []string
			do := func(what string) { did = append(did, what) }
			err := uninstallSteps{
				closeTray: func() (func(), error) {
					do("close tray")
					return func() { do("release") }, tt.trayErr
				},
				deleteFiles:   func() error { do("delete files"); return tt.delErr },
				clearRegistry: func() error { do("clear registry"); return nil },
			}.run()
			if wantErr := tt.trayErr != nil || tt.delErr != nil; (err != nil) != wantErr {
				t.Errorf("error: %v", err)
			}
			if !slices.Equal(did, tt.want) {
				t.Errorf("did %q, want %q", did, tt.want)
			}
		})
	}
}

func TestWithErrorFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blip-uninstall.log")
	failed := errors.New("it didn't work")
	err := withErrorFile(path, "v1.2.3", time.Now(), func() error { return failed })
	if !errors.Is(err, failed) || !strings.Contains(err.Error(), path) {
		t.Errorf("error: %v", err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "it didn't work") || !strings.Contains(string(data), "v1.2.3") {
		t.Errorf("file: %q", data)
	}
	if err := withErrorFile(path, "", time.Now(), func() error { return nil }); err != nil || exists(path) {
		t.Errorf("after one that worked: %v, file still there: %v", err, exists(path))
	}
}
