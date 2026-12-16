package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestValidID(t *testing.T) {
	tests := []struct {
		id   string
		want bool
	}{
		{"0f91fc99-9661-47ac-ab7d-4a02b716a303", true},
		{"abc_DEF-123", true},
		{"", false},
		{"../evil", false},
		{`a\b`, false},
		{"has space", false},
		{"a.json", false},
	}
	for _, tt := range tests {
		if got := ValidID(tt.id); got != tt.want {
			t.Errorf("ValidID(%q) = %v, want %v", tt.id, got, tt.want)
		}
	}
}

func TestWriteReadRemove(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 16, 18, 40, 5, 0, time.UTC)
	s := Status{
		SessionID: "0f91fc99-9661-47ac-ab7d-4a02b716a303",
		State:     Working,
		Event:     "UserPromptSubmit",
		Cwd:       `C:\work`,
		ClaudePID: 1234,
		Updated:   now,
	}
	if err := Write(dir, s); err != nil {
		t.Fatal(err)
	}
	// Overwriting works too (rename over an existing file).
	s.State = Done
	if err := Write(dir, s); err != nil {
		t.Fatal(err)
	}
	got, err := Read(dir, s.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != Done || got.ClaudePID != 1234 || !got.Updated.Equal(now) || got.Cwd != `C:\work` {
		t.Errorf("read back %+v", got)
	}

	// No temp files left behind.
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != s.SessionID+".json" {
		t.Errorf("folder holds %v, want just the status file", entries)
	}

	if err := Remove(dir, s.SessionID); err != nil {
		t.Fatal(err)
	}
	if err := Remove(dir, s.SessionID); err != nil {
		t.Errorf("removing a missing file should be fine, got %v", err)
	}
}

func TestWriteRejectsBadID(t *testing.T) {
	dir := t.TempDir()
	if err := Write(dir, Status{SessionID: "../x"}); err == nil {
		t.Error("expected an error for a bad session id")
	}
	if _, err := os.Stat(filepath.Join(dir, "..", "x.json")); err == nil {
		t.Error("wrote outside the folder")
	}
}
