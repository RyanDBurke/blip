package tray

import (
	"testing"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/art"
	"github.com/RyanDBurke/blip/internal/overview"
	"github.com/RyanDBurke/blip/internal/session"
)

func TestHoverRows(t *testing.T) {
	rows := hoverRows(nil)
	if len(rows) != 2 || rows[0].title != "Session" || rows[0].status != "Status" || !rows[0].gray {
		t.Fatalf("no sessions: rows = %+v", rows)
	}
	if rows[1].title != "No sessions open" || rows[1].status != "SLEEPING" || rows[1].state != art.Sleeping {
		t.Errorf("no sessions: row = %+v", rows[1])
	}

	rows = hoverRows([]overview.Entry{{Title: "api", State: session.Needs}})
	if want := (hoverRow{title: "api", status: "NEEDS YOUR INPUT", dot: true, state: art.Needs}); len(rows) != 2 || rows[1] != want {
		t.Errorf("one session: rows = %+v, want %+v after the headings", rows, want)
	}

	rows = hoverRows(make([]overview.Entry, maxHoverRows+3))
	if last := rows[len(rows)-1]; len(rows) != maxHoverRows+2 || last.title != "+3 more" || last.dot {
		t.Errorf("many sessions: %d rows, last %+v", len(rows), last)
	}
}

func TestPlaceHover(t *testing.T) {
	bottomBar := windows.Rect{Right: 1920, Bottom: 1032}
	topBar := windows.Rect{Top: 48, Right: 1920, Bottom: 1080}
	tests := []struct {
		name       string
		icon, work windows.Rect
		x, y       int
	}{
		{"over the icon", windows.Rect{Left: 1000, Top: 1040, Right: 1024, Bottom: 1072}, bottomBar, 912, 924},
		{"kept on screen", windows.Rect{Left: 1890, Top: 1040, Right: 1914, Bottom: 1072}, bottomBar, 1712, 924},
		{"in the ^ overflow", windows.Rect{Left: 1000, Top: 900, Right: 1024, Bottom: 924}, bottomBar, 912, 792},
		{"under a top taskbar", windows.Rect{Left: 1000, Top: 8, Right: 1024, Bottom: 40}, topBar, 912, 56},
	}
	for _, tt := range tests {
		if x, y := placeHover(tt.icon, tt.work, 200, 100, 8); x != tt.x || y != tt.y {
			t.Errorf("%s: at %d,%d, want %d,%d", tt.name, x, y, tt.x, tt.y)
		}
	}
}
