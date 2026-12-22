package hook

import (
	"path/filepath"
	"testing"
	"time"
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
