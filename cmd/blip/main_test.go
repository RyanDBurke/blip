package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestMain lets the test program stand in for blip.exe: with
// BLIP_TEST_MAIN set, it runs main with its arguments.
func TestMain(m *testing.M) {
	if os.Getenv("BLIP_TEST_MAIN") != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

// Issue #57: a panic isn't covered

// Whatever it's given, `blip hook` exits 0 and prints nothing.
func TestHookIsSilent(t *testing.T) {
	const id = "0f91fc99-9661-47ac-ab7d-4a02b716a303"
	event := func(response string) string {
		return `{"session_id":"` + id + `","transcript_path":"t","cwd":"C:\\work","hook_event_name":"PostToolUse",` +
			`"tool_name":"Bash","tool_response":"` + response + `","tool_use_id":"x"}`
	}
	tests := []struct {
		name, in string
		writes   bool // leaves a status file
	}{
		{"good", event("ok"), true},
		{"huge", event(strings.Repeat("a", 17<<20)), true},
		{"bad", "not json", false},
		{"empty", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			local := t.TempDir()
			cmd := exec.Command(os.Args[0], "hook")
			cmd.Env = append(os.Environ(), "BLIP_TEST_MAIN=1", "LOCALAPPDATA="+local)
			cmd.Stdin = strings.NewReader(tt.in)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Errorf("blip hook: %v", err)
			}
			if len(out) != 0 {
				t.Errorf("printed %q", out)
			}
			_, err = os.Stat(filepath.Join(local, "Blip", "sessions", id+".json"))
			if wrote := err == nil; wrote != tt.writes {
				t.Errorf("wrote a status file: %v, want %v", wrote, tt.writes)
			}
		})
	}
}
