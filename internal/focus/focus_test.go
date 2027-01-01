package focus

import (
	"errors"
	"os"
	"os/exec"
	"slices"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestParentWindow(t *testing.T) {
	// at is a start time, in seconds after the first process.
	at := func(s int) time.Time { return time.Unix(int64(1000+s), 0) }

	// The processes on a made-up PC. Those with no name have exited.
	procs := map[uint32]procInfo{
		1: {"explorer.exe", 0, at(0)},

		// Git Bash, twice.
		10: {"mintty.exe", 1, at(10)},
		11: {"", 10, at(11)},
		12: {"bash.exe", 11, at(12)},
		13: {"bash.exe", 12, at(13)},
		14: {"claude.exe", 13, at(13)}, // same time as its parent: still its child
		20: {"mintty.exe", 1, at(20)},
		21: {"", 20, at(21)},
		22: {"bash.exe", 21, at(22)},
		23: {"claude.exe", 22, at(23)},

		// Git Bash with shells inside shells: mintty is 10th.
		30: {"mintty.exe", 1, at(30)},
		31: {"", 30, at(31)},
		32: {"bash.exe", 31, at(32)},
		33: {"bash.exe", 32, at(33)},
		34: {"", 33, at(34)},
		35: {"bash.exe", 34, at(35)},
		36: {"bash.exe", 35, at(36)},
		37: {"", 36, at(37)},
		38: {"sh.exe", 37, at(38)},
		39: {"claude.exe", 38, at(39)},

		// VS Code: the window belongs to the outer Code.exe.
		40: {"Code.exe", 1, at(40)},
		41: {"Code.exe", 40, at(41)},
		42: {"powershell.exe", 41, at(42)},
		43: {"claude.exe", 42, at(43)},

		// No window below Explorer.
		50: {"powershell.exe", 1, at(50)},
		51: {"claude.exe", 50, at(51)},

		// The parent has gone and another program got its ID.
		60: {"notepad.exe", 1, at(69)},
		61: {"claude.exe", 60, at(61)},
		// The same, one level further up, past a process that has exited.
		62: {"", 60, at(62)},
		63: {"claude.exe", 62, at(63)},

		// Windows doesn't know the parent any more.
		70: {"claude.exe", 999, at(70)},

		// Start times unknown.
		80: {"mintty.exe", 1, time.Time{}},
		81: {"", 80, time.Time{}},
		82: {"claude.exe", 81, at(82)},

		// Each other's parent.
		90: {"bash.exe", 91, at(90)},
		91: {"bash.exe", 90, at(90)},
	}
	// Which of them have a window.
	windowed := map[uint32]windows.HWND{1: 0x1, 10: 0x10, 20: 0x20, 30: 0x30, 40: 0x40, 60: 0x60, 80: 0x80}

	lookup := func(pid uint32) (procInfo, bool) {
		p, ok := procs[pid]
		return p, ok
	}
	windowOf := func(pid uint32) windows.HWND { return windowed[pid] }

	tests := []struct {
		name string
		pid  uint32
		want windows.HWND
	}{
		{"Git Bash", 14, 0x10},
		{"another Git Bash", 23, 0x20},
		{"Git Bash, shells inside shells", 39, 0x30},
		{"VS Code", 43, 0x40},
		{"only Explorer has a window", 51, 0},
		{"parent's ID reused", 61, 0},
		{"parent's ID reused, past an exited process", 63, 0},
		{"parent unknown to Windows", 70, 0},
		{"start times unknown", 82, 0x80},
		{"loop of parents", 90, 0},
		{"no process", 0, 0},
	}
	for _, tt := range tests {
		if got := parentWindow(tt.pid, lookup, windowOf); got != tt.want {
			t.Errorf("%s: parentWindow(%d) = %#x, want %#x", tt.name, tt.pid, got, tt.want)
		}
	}
}

func TestFind(t *testing.T) {
	const (
		pid      = 100
		console  = windows.HWND(0x1)
		terminal = windows.HWND(0x2)
		parent   = windows.HWND(0x3)
	)
	tests := []struct {
		name      string
		pid       uint32
		console   windows.HWND
		class     string // the console's
		owner     windows.HWND
		visible   []windows.HWND
		parent    windows.HWND
		want      windows.HWND
		wantTitle string
	}{
		{"Windows Terminal", pid, console, "PseudoConsoleWindow", terminal, []windows.HWND{terminal}, parent, terminal, "my tab"},
		{"classic console", pid, console, "ConsoleWindowClass", 0, []windows.HWND{console}, parent, console, ""},
		{"the console's owner is hidden", pid, console, "PseudoConsoleWindow", terminal, nil, parent, parent, ""},
		{"hidden classic console", pid, console, "ConsoleWindowClass", 0, nil, parent, parent, ""},
		{"visible, but not a classic console", pid, console, "PseudoConsoleWindow", 0, []windows.HWND{console}, parent, parent, ""},
		{"no console", pid, 0, "", 0, nil, parent, parent, ""},
		{"no window anywhere", pid, 0, "", 0, nil, 0, 0, ""},
		{"no process", 0, console, "ConsoleWindowClass", terminal, []windows.HWND{console, terminal}, parent, 0, ""},
	}
	for _, tt := range tests {
		got, title := find(tt.pid, lookups{
			console: func(uint32) (windows.HWND, string) { return tt.console, "my tab" },
			owner:   func(windows.HWND) windows.HWND { return tt.owner },
			visible: func(h windows.HWND) bool { return slices.Contains(tt.visible, h) },
			class:   func(windows.HWND) string { return tt.class },
			parent:  func(uint32) windows.HWND { return tt.parent },
		})
		if got != tt.want || title != tt.wantTitle {
			t.Errorf("%s: find = %#x, %q, want %#x, %q", tt.name, got, title, tt.want, tt.wantTitle)
		}
	}
}

func TestProcess(t *testing.T) {
	cmd := exec.Command("cmd.exe", "/c", "exit 0")
	before := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := uint32(cmd.Process.Pid)
	// A handle of our own, so Windows still knows the process once it exits,
	// as mintty has for the one between it and the shell.
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}

	p, ok := process(pid)
	if !ok || p.parent != uint32(os.Getpid()) {
		t.Errorf("process that has exited = %+v, %v; want parent %d", p, ok, os.Getpid())
	}
	if d := p.started.Sub(before).Abs(); d > 10*time.Second {
		t.Errorf("process that has exited: started %v, want about %v", p.started, before)
	}

	if p, ok := process(uint32(os.Getpid())); !ok || p.name == "" || p.started.IsZero() {
		t.Errorf("running process = %+v, %v; want its name and start time", p, ok)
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

// The search for a window goes on past a process that has exited, unlike
// hook.lookup.
func TestProcessExited(t *testing.T) {
	info, ok := process(exited(t))
	if !ok || info.name != "" || info.parent != uint32(os.Getpid()) || info.started.IsZero() {
		t.Errorf("got %+v, %v, want the parent and start time, without a name", info, ok)
	}
}
