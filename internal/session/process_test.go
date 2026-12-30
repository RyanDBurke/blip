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

func writeStatus(t *testing.T, dir string, s Status) {
	t.Helper()
	if err := Write(dir, s); err != nil {
		t.Fatal(err)
	}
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
	writeStatus(t, dir, Status{SessionID: "alive", State: Working, ClaudePID: me, ClaudeStarted: startTime(t, me)})
	writeStatus(t, dir, Status{SessionID: "unknown", State: Working, Updated: time.Now()})
	writeStatus(t, dir, Status{SessionID: "gone", State: Needs, ClaudePID: exitedPID(t), ClaudeStarted: time.Now()})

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

// A session whose claude.exe was never found can't be checked, so it's dropped
// once it has been quiet for long enough. Others never are.
func TestPruneQuiet(t *testing.T) {
	me := uint32(os.Getpid())
	tests := []struct {
		name  string
		s     Status
		quiet time.Duration
		kept  bool
	}{
		{"never found, quiet for 11 hours", Status{}, 11 * time.Hour, true},
		{"never found, quiet for 13 hours", Status{}, 13 * time.Hour, false},
		{"never found, saved time in the future", Status{}, -time.Hour, true},
		{"running, quiet for 13 hours", Status{ClaudePID: me, ClaudeStarted: startTime(t, me)}, 13 * time.Hour, true},
	}
	for _, tt := range tests {
		dir := t.TempDir()
		tt.s.SessionID, tt.s.State, tt.s.Updated = "x", Needs, time.Now().Add(-tt.quiet)
		if err := Write(dir, tt.s); err != nil {
			t.Fatal(err)
		}
		Prune(dir)
		if kept := len(ReadAll(dir)) == 1; kept != tt.kept {
			t.Errorf("%s: kept = %v, want %v", tt.name, kept, tt.kept)
		}
	}
}

// A copy of a status file, left from when the session had another claude.exe,
// isn't a session, and doesn't get the real file deleted.
func TestCopiedFile(t *testing.T) {
	dir := t.TempDir()
	if err := Write(dir, Status{SessionID: "x", State: Done, ClaudePID: exitedPID(t), ClaudeStarted: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(Path(dir, "x"), filepath.Join(dir, "x - Copy.json")); err != nil {
		t.Fatal(err)
	}
	me := uint32(os.Getpid())
	if err := Write(dir, Status{SessionID: "x", State: Working, ClaudePID: me, ClaudeStarted: startTime(t, me)}); err != nil {
		t.Fatal(err)
	}
	if all := ReadAll(dir); len(all) != 1 || all[0].State != Working {
		t.Errorf("ReadAll = %+v, want only the real session", all)
	}
	if n := Prune(dir); n != 0 {
		t.Errorf("Prune removed %d, want 0", n)
	}
	if _, err := os.Stat(Path(dir, "x")); err != nil {
		t.Errorf("the real file: %v", err)
	}
}
