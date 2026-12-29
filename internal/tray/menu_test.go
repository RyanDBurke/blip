package tray

import (
	"testing"

	"github.com/RyanDBurke/blip/internal/setup"
)

func TestSettingText(t *testing.T) {
	s := settings{perSession: true, blink: blinking{setup.Red: true}, zoom: zooming{now: 150, most: 200}}
	want := []string{"One icon per session, on", "Start with Windows, off", "Blinking dots",
		"Zoom, 150%, Left and Right change it", "Exit"}
	rows := settingRows(s)
	for i, r := range rows {
		if got := r.text(); got != want[i] {
			t.Errorf("row %d is %q, want %q", i, got, want[i])
		}
	}
	for part, want := range []string{
		"Blinking dots",
		"Blinking dots, Needs your input or API error, on",
		"Blinking dots, Thinking, off",
		"Blinking dots, Done or stopped, off",
	} {
		r := rows[2]
		r.part = part
		if got := r.text(); got != want {
			t.Errorf("dot %d is %q, want %q", part, got, want)
		}
	}
}

// A changed setting shows below the same sessions, and the keyboard stays on
// its control.
func TestWithSettings(t *testing.T) {
	sessionRows, _ := newRows(sessions(3), 15)
	rows := append(sessionRows, settingRows(settings{})...)
	rows[5].part = 2
	got := withSettings(rows, settings{startup: true, blink: blinking{setup.Yellow: true}})
	if len(got) != len(rows) || got[0] != rows[0] || got[2] != rows[2] {
		t.Fatalf("the sessions changed: %+v", got)
	}
	if !got[4].on || got[5].part != 2 || !got[5].blink[setup.Yellow] {
		t.Errorf("settings %+v", got[3:])
	}
	if rows[4].on {
		t.Error("the old rows changed too")
	}
}
