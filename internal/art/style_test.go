package art

import (
	"image"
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
	custom := []*image.NRGBA{Trim(blip(t))}
	fill := Frames(Working)[0]
	tests := []struct {
		name   string
		style  Style
		custom []*image.NRGBA
		want   *image.NRGBA
	}{
		{name: "dot", style: DotOnly, want: RenderBigDot(24, fill, DefaultRing)},
		{name: "dot, custom art", style: DotOnly, custom: custom, want: RenderBigDot(24, fill, DefaultRing)},
		{name: "Blip", style: BlipOnColor, want: RenderOnColor(24, Working, fill)},
		{name: "Blip, custom art", style: BlipOnColor, custom: custom, want: Render(custom, 24, fill, DefaultRing)},
	}
	for _, tt := range tests {
		got := RenderStyle(tt.style, tt.custom, 24, Working, fill, DefaultRing)
		if string(got.Pix) != string(tt.want.Pix) {
			t.Errorf("%s: wrong picture", tt.name)
		}
	}
}

// The art's own backgrounds are the dots' colors, so both styles match.
func TestOnColorArtMatchesDots(t *testing.T) {
	for _, s := range []State{Done, Stopped, Working, Needs} {
		fill := Frames(s)[0]
		if got := onColor[s].NRGBAAt(0, 0); got != fill {
			t.Errorf("%s: art's background = %v, want %v", s, got, fill)
		}
		// So the bright frame at 24 px is the art exactly as drawn.
		if got := RenderOnColor(24, s, fill); string(got.Pix) != string(onColor[s].Pix) {
			t.Errorf("%s: 24 px isn't the art as drawn", s)
		}
	}
}

// Every frame fills the icon with its color, at every size.
func TestRenderOnColor(t *testing.T) {
	for _, size := range []int{16, 20, 24, 28, 32, 40, 48} {
		for _, s := range States {
			for _, fill := range Frames(s) {
				img := RenderOnColor(size, s, fill)
				if img.Bounds() != image.Rect(0, 0, size, size) {
					t.Fatalf("%s at %d: got %v", s, size, img.Bounds())
				}
				for _, p := range [][2]int{{0, 0}, {size - 1, 0}, {0, size - 1}, {size - 1, size - 1}, {size / 2, 0}} {
					if got := img.NRGBAAt(p[0], p[1]); got != fill {
						t.Errorf("%s at %d: pixel %v = %v, want %v", s, size, p, got, fill)
					}
				}
				if got := img.NRGBAAt(size/2, size/2); got == fill {
					t.Errorf("%s at %d: no Blip in the middle", s, size)
				}
			}
		}
	}
}

// The art is symmetric, and shrinking keeps it so.
func TestRenderOnColorSymmetric(t *testing.T) {
	for _, size := range []int{16, 20, 32} {
		img := RenderOnColor(size, Done, Frames(Done)[0])
		for y := range size {
			for x := range size {
				if a, b := img.NRGBAAt(x, y), img.NRGBAAt(size-1-x, y); a != b {
					t.Fatalf("%d px: (%d,%d) = %v, its mirror = %v", size, x, y, a, b)
				}
			}
		}
	}
}
