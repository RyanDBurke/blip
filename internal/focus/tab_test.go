package focus

import (
	"slices"
	"testing"
)

func TestMatching(t *testing.T) {
	tabs := []string{"✳ Fix the login bug", "◐ Session limit", "✳ Claude Code", "Windows PowerShell", "✳ Claude Code"}
	tests := []struct {
		title string
		want  []int
	}{
		{"✳ Fix the login bug", []int{0}},
		{"◐ Session limit", []int{1}},
		{"✳ Claude Code", []int{2, 4}},        // shared: switchTab uses a marker title
		{"◑ Session limit", nil},              // the spinner turned: no match
		{"Fix the login bug", nil},            // exact titles only
		{"Blip: finding tab 1234", nil},       // the marker not shown yet
		{"windows powershell", nil},           // case matters
		{"✳ Fix the login bug and more", nil}, // no prefix matches
	}
	for _, tt := range tests {
		if got := matching(tabs, tt.title); !slices.Equal(got, tt.want) {
			t.Errorf("matching(%q) = %v, want %v", tt.title, got, tt.want)
		}
	}
	if got := matching(nil, "✳ Claude Code"); got != nil {
		t.Errorf("matching with no tabs = %v, want nil", got)
	}
}
