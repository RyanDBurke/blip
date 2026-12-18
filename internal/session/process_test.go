package session

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// startTime asks Windows when a process started, the way the hook records it.
func startTime(t *testing.T, pid uint32) time.Time {
	t.Helper()
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
		t.Fatal(err)
	}
	return time.Unix(0, created.Nanoseconds())
}

// exitedPID runs a short program to the end and returns its (now unused) ID.
func exitedPID(t *testing.T) uint32 {
	t.Helper()
	cmd := exec.Command("cmd.exe", "/c", "exit 0")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return uint32(cmd.Process.Pid)
}

func TestRunning(t *testing.T) {
	me := uint32(os.Getpid())
	started := startTime(t, me)
	tests := []struct {
		name string
		s    Status
		want bool
	}{
		{"running", Status{ClaudePID: me, ClaudeStarted: started}, true},
		{"no start time recorded", Status{ClaudePID: me}, true},
		{"claude.exe never found", Status{}, true},
		{"process ID reused", Status{ClaudePID: me, ClaudeStarted: started.Add(-time.Hour)}, false},
		{"exited", Status{ClaudePID: exitedPID(t), ClaudeStarted: started}, false},
	}
	for _, tt := range tests {
		if got := Running(tt.s); got != tt.want {
			t.Errorf("%s: Running = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestPrune(t *testing.T) {
	dir := t.TempDir()
	me := uint32(os.Getpid())
	// AUDIT_0035: setup errors are ignored in this file (see docs/audit.md)
	Write(dir, Status{SessionID: "alive", State: Working, ClaudePID: me, ClaudeStarted: startTime(t, me)})
	Write(dir, Status{SessionID: "unknown", State: Working})
	Write(dir, Status{SessionID: "gone", State: Needs, ClaudePID: exitedPID(t), ClaudeStarted: time.Now()})

	if n := Prune(dir); n != 1 {
		t.Errorf("Prune removed %d, want 1", n)
	}
	var left []string
	for _, s := range ReadAll(dir) {
		left = append(left, s.SessionID)
	}
	if len(left) != 2 || left[0] != "alive" || left[1] != "unknown" {
		t.Errorf("left %v, want [alive unknown]", left)
	}
	if _, err := os.Stat(filepath.Join(dir, "gone.json")); !os.IsNotExist(err) {
		t.Error("gone.json still there")
	}
}
