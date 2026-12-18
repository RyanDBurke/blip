package setup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExpandKnownFolder(t *testing.T) {
	local := os.Getenv("LOCALAPPDATA")
	tests := []struct{ in, want string }{
		{`{F1B32785-6FBA-4FCF-9D55-7B8E7F157091}\Blip\blip-tray.exe`, filepath.Join(local, `Blip\blip-tray.exe`)},
		{`C:\Tools\app.exe`, `C:\Tools\app.exe`},
		{`{not-a-guid}\x.exe`, `{not-a-guid}\x.exe`},
		{`{unclosed\x.exe`, `{unclosed\x.exe`},
	}
	for _, tt := range tests {
		if got := expandKnownFolder(tt.in); !samePath(got, tt.want) {
			t.Errorf("expandKnownFolder(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestPinnedName(t *testing.T) {
	// Icon 1 keeps the name older versions wrote, so it isn't pinned again
	// after an upgrade (the user may have moved it since).
	for uid, want := range map[uint32]string{1: "PinnedOnce", 2: "PinnedOnce2", 3: "PinnedOnce3", 5: "PinnedOnce5"} {
		if got := pinnedName(uid); got != want {
			t.Errorf("pinnedName(%d) = %q, want %q", uid, got, want)
		}
	}
}

func TestSamePath(t *testing.T) {
	if !samePath(`C:\Users\A\Blip\blip-tray.exe`, `c:\users\a\blip\BLIP-TRAY.EXE`) {
		t.Error("case should be ignored")
	}
	if samePath("", "") {
		t.Error("empty paths never match")
	}
}
