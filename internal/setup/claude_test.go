package setup

import (
	"errors"
	"strings"
	"testing"
)

func TestOlderVersion(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"2.1.334", "2.1.335", true},
		{"2.1.335", "2.1.335", false},
		{"2.1.355", "2.1.335", false},
		{"2.1.99", "2.1.335", true}, // numbers, not text
		{"2.0.900", "2.1.335", true},
		{"2.2.0", "2.1.335", false},
		{"1.9.999", "2.1.335", true},
		{"10.0.0", "2.1.335", false},
	}
	for _, tt := range tests {
		if got := olderVersion(tt.a, tt.b); got != tt.want {
			t.Errorf("olderVersion(%s, %s) = %v", tt.a, tt.b, got)
		}
	}
}

func TestVersionPattern(t *testing.T) {
	for out, want := range map[string]string{
		"2.1.355 (Claude Code)\r\n": "2.1.355",
		"Claude Code v2.1.355":      "2.1.355",
		"something else":            "",
		"":                          "",
	} {
		if got := versionPattern.FindString(out); got != want {
			t.Errorf("%q: %q, want %q", out, got, want)
		}
	}
}

// Install says when Claude Code is too old, before asking and also when
// there's nothing to install, and installs all the same.
func TestInstallChecksClaude(t *testing.T) {
	tests := []struct {
		name, version string
		err           error
		want          string // "" = no note
	}{
		{"older", "2.1.334", nil, "you have Claude Code 2.1.334, and Blip needs 2.1.335 or later"},
		{"new enough", "2.1.335", nil, ""},
		{"not found", "", errors.New("not in PATH"), "couldn't check"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o, out := testOptions(t, "y\n")
			o.ClaudeVersion = func() (string, error) { return tt.version, tt.err }
			for _, step := range []string{"Install Blip?", "already installed"} {
				out.Reset()
				if err := Install(o); err != nil {
					t.Fatal(err)
				}
				note, rest, found := strings.Cut(out.String(), step)
				if !found {
					t.Fatalf("no %q:\n%s", step, out)
				}
				if strings.Contains(rest, "Note:") || strings.Contains(note, "Note:") != (tt.want != "") || !strings.Contains(note, tt.want) {
					t.Errorf("before %q, want %q:\n%s", step, tt.want, out)
				}
			}
		})
	}
}
