package setup

import (
	"encoding/base64"
	"testing"
	"time"
	"unicode/utf16"
)

func TestNewAppEntry(t *testing.T) {
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	e := newAppEntry(`C:\Users\a\AppData\Local\Blip`, "v0.3.1", 6_600_000, now)
	wantStrs := map[string]string{
		"DisplayName":          "Blip",
		"DisplayVersion":       "0.3.1",
		"Publisher":            "RyanDBurke",
		"DisplayIcon":          `C:\Users\a\AppData\Local\Blip\blip.exe,0`,
		"InstallLocation":      `C:\Users\a\AppData\Local\Blip`,
		"InstallDate":          "20261217",
		"UninstallString":      `"C:\Users\a\AppData\Local\Blip\blip.exe" uninstall`,
		"QuietUninstallString": `"C:\Users\a\AppData\Local\Blip\blip.exe" uninstall --yes`,
	}
	for name, want := range wantStrs {
		if got := e.strs[name]; got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if got := e.dwords["EstimatedSize"]; got != 6446 { // KB, rounded up
		t.Errorf("EstimatedSize = %d, want 6446", got)
	}
	if e.dwords["NoModify"] != 1 || e.dwords["NoRepair"] != 1 {
		t.Error("Modify and Repair buttons should be hidden")
	}
}

func TestCanDeleteDataDir(t *testing.T) {
	tests := []struct {
		dir  string
		want bool
	}{
		{`C:\Users\a\AppData\Local\Blip`, true},
		{`C:\Users\a\AppData\Local\blip`, true},
		{`Blip`, false}, // LOCALAPPDATA unset
		{`C:\Users\a\AppData\Local`, false},
		{`C:\`, false},
		{``, false},
	}
	for _, tt := range tests {
		if got := canDeleteDataDir(tt.dir); got != tt.want {
			t.Errorf("canDeleteDataDir(%q) = %v, want %v", tt.dir, got, tt.want)
		}
	}
}

func TestEncodePS(t *testing.T) {
	script := `[IO.Directory]::Delete('C:\it''s\Blip', $true) é`
	b, err := base64.StdEncoding.DecodeString(encodePS(script))
	if err != nil {
		t.Fatal(err)
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
	}
	if got := string(utf16.Decode(u)); got != script {
		t.Errorf("decoded %q, want %q", got, script)
	}
}
