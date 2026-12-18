package art

import (
	"image"
	"testing"
)

// The mark shows only when there is one, and the icon beside it is unchanged.
func TestRenderMarked(t *testing.T) {
	for _, size := range []int{16, 20, 24, 32} {
		icon := RenderBigDot(size, Frames(Needs)[0], LightRing)
		for _, mark := range []Mark{NoMark, Tick, Bullet} {
			img := RenderMarked(mark, icon, LightRing)
			if img.Bounds() != image.Rect(0, 0, 2*size, size) {
				t.Fatalf("size %d: bounds = %v", size, img.Bounds())
			}
			marked := false
			for y := range size {
				for x := range size {
					marked = marked || img.NRGBAAt(x, y).A > 0
					if got, want := img.NRGBAAt(size+x, y), icon.NRGBAAt(x, y); got != want {
						t.Fatalf("size %d: icon pixel %d,%d = %v, want %v", size, x, y, got, want)
					}
				}
			}
			if marked != (mark != NoMark) {
				t.Errorf("size %d, mark %d: something drawn = %v", size, mark, marked)
			}
		}
	}
}
