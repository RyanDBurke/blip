package art

import (
	"image/color"
	"testing"
)

func TestRenderBigDot(t *testing.T) {
	for _, size := range []int{16, 20, 24, 28, 32, 40, 48} {
		for _, s := range States {
			for _, fill := range Frames(s) {
				img := RenderBigDot(size, fill, DefaultRing)
				if img.Bounds().Dx() != size || img.Bounds().Dy() != size {
					t.Fatalf("%s at %d: got %v", s, size, img.Bounds())
				}
				// The middle is the state's color.
				if got := img.NRGBAAt(size/2, size/2); got != fill {
					t.Errorf("%s at %d: center = %v, want %v", s, size, got, fill)
				}
				// The corners and the 1 px margin are clear.
				for _, p := range [][2]int{{0, 0}, {size - 1, 0}, {0, size - 1}, {size - 1, size - 1}, {size / 2, 0}, {0, size / 2}} {
					if a := img.NRGBAAt(p[0], p[1]).A; a != 0 {
						t.Errorf("%s at %d: pixel %v alpha %d, want clear", s, size, p, a)
					}
				}
				// Just inside the top edge is the ring.
				if got := img.NRGBAAt(size/2, 1); got.A == 0 || got.R < 0xC0 || got.G < 0xC0 || got.B < 0xC0 {
					t.Errorf("%s at %d: top edge = %v, want the light ring", s, size, got)
				}
				// Round and centered: the same left to right and top to bottom.
				for y := 0; y < size; y++ {
					for x := 0; x < size; x++ {
						a := img.NRGBAAt(x, y)
						if b := img.NRGBAAt(size-1-x, y); a != b {
							t.Fatalf("%s at %d: not symmetric at (%d,%d): %v vs %v", s, size, x, y, a, b)
						}
						if b := img.NRGBAAt(x, size-1-y); a != b {
							t.Fatalf("%s at %d: not symmetric at (%d,%d): %v vs %v", s, size, x, y, a, b)
						}
					}
				}
			}
		}
	}
}

func TestRenderBigDotSmoothEdges(t *testing.T) {
	// Some edge pixels are partly transparent, so the circle isn't jagged.
	img := RenderBigDot(16, red, white)
	partial := 0
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			if a := img.NRGBAAt(x, y).A; a > 0 && a < 255 {
				partial++
			}
		}
	}
	if partial == 0 {
		t.Error("no partly transparent edge pixels")
	}
}

func TestRenderStyle(t *testing.T) {
	sources, err := LoadSources("")
	if err != nil {
		t.Fatal(err)
	}
	fill := color.NRGBA{0x43, 0xC0, 0x5A, 0xFF}
	blip := RenderStyle(BlipAndDot, sources, 24, fill, DefaultRing)
	if want := Render(sources, 24, fill, DefaultRing); string(blip.Pix) != string(want.Pix) {
		t.Error("BlipAndDot differs from Render")
	}
	dot := RenderStyle(DotOnly, sources, 24, fill, DefaultRing)
	if want := RenderBigDot(24, fill, DefaultRing); string(dot.Pix) != string(want.Pix) {
		t.Error("DotOnly differs from RenderBigDot")
	}
}
