package tray

import (
	"testing"

	"github.com/RyanDBurke/blip/internal/art"
	"github.com/RyanDBurke/blip/internal/win"
)

// The menus and the popup show the same picture as the taskbar, in either style.
func TestPictureFollowsStyle(t *testing.T) {
	size := win.SmallIconSize()
	for _, s := range art.States {
		fill := art.Frames(s)[0]
		for _, light := range []bool{false, true} {
			dot := picture(art.DotOnly, s, light)
			if want := art.RenderBigDot(size, fill, art.RingFor(light)); string(dot.Pix) != string(want.Pix) {
				t.Errorf("%s, light %v: Single dot isn't the dot", s, light)
			}
			blip := picture(art.BlipOnColor, s, light)
			if want := art.RenderOnColor(size, s, fill); string(blip.Pix) != string(want.Pix) {
				t.Errorf("%s, light %v: Blip isn't Blip on the state's color", s, light)
			}
		}
	}
}
