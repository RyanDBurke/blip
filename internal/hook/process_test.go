package hook

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// The tray must not run in the hook's working directory, the user's project:
// Windows wouldn't let them delete or rename it while Blip runs.
func TestTrayCommandFolder(t *testing.T) {
	home := `C:\Users\me\AppData\Local\Blip`
	cmd := trayCommand(filepath.Join(home, "blip.exe"))
	if want := filepath.Join(home, "blip-tray.exe"); cmd.Path != want {
		t.Errorf("starts %q, want %q", cmd.Path, want)
	}
	if cmd.Dir != home {
		t.Errorf("starts in %q, want %q", cmd.Dir, home)
	}
}

// Every call gives the same time, shortly before now.
func TestProcessStarted(t *testing.T) {
	got := processStarted()
	if again := processStarted(); !again.Equal(got) {
		t.Errorf("start time changed from %v to %v", got, again)
	}
	if age := time.Since(got); age < 0 || age > time.Hour {
		t.Errorf("started %v ago", age)
	}
}

// An update renames the exe of a running Claude Code, which must still count.
func TestIsClaude(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"claude.exe", true},
		{"Claude.EXE", true},
		{"claude.exe.old.1798046154848.15920", true}, // native installer
		{"claude.exe.old.1787789613137", true},       // npm
		{"CLAUDE.EXE.OLD.1.2", true},
		{"claude.exe.old", false},
		{"claude.exe.older", false},
		{"claude.exe.bak", false},
		{"notclaude.exe", false},
		{"claude-helper.exe", false},
		{"claude.old.1.exe", false},
		{"cmd.exe", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := isClaude(tt.name); got != tt.want {
			t.Errorf("isClaude(%q) = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// exited returns the ID of a process that has exited but that Windows still
// knows, since the test holds a handle to it.
func exited(t *testing.T) uint32 {
	t.Helper()
	cmd := exec.Command("cmd.exe", "/d", "/q") // runs until its input is closed
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := uint32(cmd.Process.Pid)
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err == nil {
		t.Cleanup(func() { windows.CloseHandle(h) })
	}
	stdin.Close()
	if err := errors.Join(err, cmd.Wait()); err != nil {
		t.Fatal(err)
	}
	return pid
}

// The search for claude.exe stops at a process that has exited, unlike
// focus.process.
func TestLookupExited(t *testing.T) {
	if info, ok := lookup(uint32(os.Getpid())); !ok || info.name == "" || info.parent == 0 {
		t.Errorf("this process: %+v, %v", info, ok)
	}
	if info, ok := lookup(exited(t)); ok {
		t.Errorf("found a process that has exited: %+v", info)
	}
}
