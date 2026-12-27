package tray

import (
	"testing"

	"github.com/RyanDBurke/blip/internal/overview"
)

// A menu lists up to 15 sessions, from the top of the list: the most urgent.
func TestListed(t *testing.T) {
	for _, tt := range []struct{ sessions, shown, more int }{
		{0, 0, 0}, {1, 1, 0}, {15, 15, 0}, {16, 15, 1}, {40, 15, 25},
	} {
		entries := make([]overview.Entry, tt.sessions)
		if tt.sessions > 0 {
			entries[0].ID = "first"
		}
		shown, more := listed(entries)
		if len(shown) != tt.shown || more != tt.more {
			t.Errorf("%d sessions: lists %d and %d more, want %d and %d", tt.sessions, len(shown), more, tt.shown, tt.more)
		}
		if len(shown) > 0 && shown[0].ID != "first" {
			t.Errorf("%d sessions: the first isn't listed first", tt.sessions)
		}
	}
}
