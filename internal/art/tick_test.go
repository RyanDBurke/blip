package art

import (
	"image"
	"testing"
)

// The tick shows only when on, and the dot beside it is the usual big dot.
func TestRenderTickDot(t *testing.T) {
	fill := Frames(Needs)[0]
	for _, size := range []int{16, 20, 24, 32} {
		dot := RenderBigDot(size, fill, LightRing)
		for _, on := range []bool{true, false} {
			img := RenderTickDot(size, on, fill, LightRing)
			if img.Bounds() != image.Rect(0, 0, 2*size, size) {
				t.Fatalf("size %d: bounds = %v", size, img.Bounds())
			}
			ticked := false
			for y := range size {
				for x := range size {
					ticked = ticked || img.NRGBAAt(x, y).A > 0
					if got, want := img.NRGBAAt(size+x, y), dot.NRGBAAt(x, y); got != want {
						t.Fatalf("size %d: dot pixel %d,%d = %v, want %v", size, x, y, got, want)
					}
				}
			}
			if ticked != on {
				t.Errorf("size %d: tick drawn = %v, want %v", size, ticked, on)
			}
		}
	}
}
