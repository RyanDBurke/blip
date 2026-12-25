package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestMain lets the test program stand in for blip.exe: with
// BLIP_TEST_MAIN set, it runs main with its arguments, or a hook that panics
// if it's "panic".
func TestMain(m *testing.M) {
	switch os.Getenv("BLIP_TEST_MAIN") {
	case "":
	case "panic":
		runHook(explode)
		return
	default:
		main()
		return
	}
	os.Exit(m.Run())
}

func explode() error { panic("boom") }

// A bug in `blip hook` doesn't reach Claude Code either, and the log says where
// it was.
func TestHookPanics(t *testing.T) {
	local := t.TempDir()
	cmd := exec.Command(os.Args[0], "hook")
	cmd.Env = append(os.Environ(), "BLIP_TEST_MAIN=panic", "LOCALAPPDATA="+local)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Errorf("blip hook: %v", err)
	}
	if len(out) != 0 {
		t.Errorf("printed %q", out)
	}
	log, err := os.ReadFile(filepath.Join(local, "Blip", "blip.log"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"panic: boom\r\n", ".explode()"} {
		if !strings.Contains(string(log), want) {
			t.Errorf("log has no %q:\n%s", want, log)
		}
	}
}

// Whatever it's given, `blip hook` exits 0 and prints nothing.
func TestHookIsSilent(t *testing.T) {
	const id = "0f91fc99-9661-47ac-ab7d-4a02b716a303"
	event := func(response string) string {
		return `{"session_id":"` + id + `","transcript_path":"t","cwd":"C:\\work","hook_event_name":"PostToolUse",` +
			`"tool_name":"Bash","tool_response":"` + response + `","tool_use_id":"x"}`
	}
	tests := []struct {
		name, in string
		writes   bool     // leaves a status file
		args     []string // after "hook"
	}{
		{"good", event("ok"), true, nil},
		{"huge", event(strings.Repeat("a", 17<<20)), true, nil},
		{"bad", "not json", false, nil},
		{"empty", "", false, nil},
		{"WSL", event("ok"), true, []string{"--wsl", "Ubuntu"}},
		{"WSL without a name", event("ok"), true, []string{"--wsl"}},
		{"WSL with a bad name", event("ok"), true, []string{"--wsl", `..\x`}},
		{"unknown option", event("ok"), true, []string{"--new"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			local := t.TempDir()
			cmd := exec.Command(os.Args[0], append([]string{"hook"}, tt.args...)...)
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
