package hook

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/RyanDBurke/blip/internal/session"
)

// A WSL session is tied to the nearest wsl.exe, never to anything above WSL.
func TestFindWSL(t *testing.T) {
	at := func(min int) time.Time { return testStarted.Add(time.Duration(min) * time.Minute) }
	terminal := map[uint32]procInfo{
		1: {"explorer.exe", 0, at(0)},
		2: {"WindowsTerminal.exe", 1, at(1)},
		// WSL started from a Claude Code session on Windows, as in the trial for #49.
		3: {"claude.exe", 2, at(2)},
		4: {"bash.exe", 3, at(3)},
		5: {"wsl.exe", 4, at(4)}, // the one in System32 starts the real one
		6: {"wsl.exe", 5, at(5)},
		7: {"WSLHOST.EXE", 6, at(6)},
		8: {"WSL.EXE", 2, at(7)},
	}
	lookup := func(pid uint32) (procInfo, bool) { p, ok := terminal[pid]; return p, ok }
	tests := []struct {
		name         string
		parent, want uint32
	}{
		{"nearest of two", 6, 6},
		{"straight under the terminal", 8, 8},
		{"wsl.exe has gone", 7, 0},
		{"not in WSL", 4, 0},
		{"parent can't be opened", 99, 0},
	}
	for _, tt := range tests {
		pid, started := findWSL(tt.parent, lookup)
		if pid != tt.want || pid != 0 && !started.Equal(terminal[pid].started) {
			t.Errorf("%s: got %d started %v, want %d", tt.name, pid, started, tt.want)
		}
	}
	// On Windows nothing changes: the search goes on to claude.exe.
	if pid, _ := findAncestor(4, lookup, isClaude); pid != 3 {
		t.Errorf("claude.exe: got %d, want 3", pid)
	}
}

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name   string
		args   []string
		inWSL  bool
		distro string
	}{
		{"Windows", nil, false, ""},
		{"WSL", []string{"--wsl", "Ubuntu-24.04"}, true, "Ubuntu-24.04"},
		{"no name", []string{"--wsl"}, true, ""},
		{"bad name", []string{"--wsl", `a\b`}, true, ""},
		{"unknown option", []string{"--new", "x"}, false, ""},
	}
	for _, tt := range tests {
		if inWSL, distro := parseArgs(tt.args); inWSL != tt.inWSL || distro != tt.distro {
			t.Errorf("%s: got %v %q, want %v %q", tt.name, inWSL, distro, tt.inWSL, tt.distro)
		}
	}
}

// The status file keeps the distro through every kind of event.
func TestDistroSaved(t *testing.T) {
	d, _ := testDeps(t)
	d.InWSL, d.Distro = true, "Ubuntu"
	for i, event := range []string{"SessionStart", "UserPromptSubmit", "Stop"} {
		windowA.send(t, d, i+1, event, "p1")
		if s, _ := session.Read(d.Dir, testID); s.WSL != "Ubuntu" {
			t.Errorf("after %s: distro %q, want Ubuntu", event, s.WSL)
		}
	}
}

// Closing a window in WSL sends a SessionEnd that can't say which window it's
// from. It removes the dot unless the session's own window is still open.
func TestWSLWindowCloses(t *testing.T) {
	cmd := exec.Command("cmd", "/c", "exit")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	exited := window{uint32(cmd.Process.Pid), testStarted}
	running := window{uint32(os.Getpid()), processStarted()}
	tests := []struct {
		name       string
		tied, from window
		kept       bool
	}{
		{"its own window, wsl.exe gone", exited, unknown, false},
		{"another window", running, unknown, true},
		{"/exit", running, running, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, _ := testDeps(t)
			d.InWSL, d.Distro = true, "Ubuntu"
			tt.tied.send(t, d, 1, "SessionStart", "")
			tt.from.send(t, d, 2, "SessionEnd", "")
			if _, err := session.Read(d.Dir, testID); (err == nil) != tt.kept {
				t.Errorf("kept %v, want %v", err == nil, tt.kept)
			}
		})
	}
}
