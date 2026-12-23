package art

import (
	"image"
	"image/color"
	"testing"
)

func TestNearest(t *testing.T) {
	tests := []struct{ size, want int }{
		{16, 16}, {24, 24}, {80, 80}, // one of the sizes
		{17, 16}, {27, 28}, {41, 40}, // a custom scaling: the closest
		{18, 20}, {44, 48}, // halfway: the bigger
		{10, 16}, {96, 80}, // outside them all
	}
	for _, tt := range tests {
		if got := nearest(tt.size); got != tt.want {
			t.Errorf("nearest(%d) = %d, want %d", tt.size, got, tt.want)
		}
	}
}

// Every picture the tray or a menu can ask for is built in, at the right size
// and in the right color.
func TestDotEveryStateAndSize(t *testing.T) {
	type key struct {
		s   State
		dim bool
	}
	want := map[key]color.NRGBA{
		{Sleeping, false}: {0x9E, 0x9E, 0x9E, 0xFF},
		{Done, false}:     {0x43, 0xC0, 0x5A, 0xFF},
		{Done, true}:      {0x21, 0x60, 0x2D, 0xFF},
		{Stopped, false}:  {0x43, 0xC0, 0x5A, 0xFF}, // shares done's green
		{Stopped, true}:   {0x21, 0x60, 0x2D, 0xFF},
		{Working, false}:  {0xFF, 0xC4, 0x1A, 0xFF},
		{Working, true}:   {0x8F, 0x6A, 0x00, 0xFF},
		{Needs, false}:    {0xF2, 0x3F, 0x3F, 0xFF},
		{Needs, true}:     {0x7A, 0x1C, 0x1C, 0xFF},
	}
	for _, size := range Sizes {
		for _, s := range States {
			for _, dim := range frames(s) {
				for _, light := range []bool{false, true} {
					img := Dot(s, dim, light, size)
					if img.Bounds() != image.Rect(0, 0, size, size) {
						t.Fatalf("%s at %d: got %v", s, size, img.Bounds())
					}
					if got := img.NRGBAAt(size/2, size/2); got != want[key{s, dim}] {
						t.Errorf("%s, dim %v at %d: middle = %v, want %v", s, dim, size, got, want[key{s, dim}])
					}
					// The ring stands out against the background.
					if ring := img.NRGBAAt(size/2, 1); ring.A == 0 || (ring.R < 0x80) != light {
						t.Errorf("%s at %d, light %v: ring = %v", s, size, light, ring)
					}
				}
			}
		}
	}
}

func TestFramesCanBlinkUnlessSleeping(t *testing.T) {
	for _, s := range States {
		n, want := len(frames(s)), 2
		if s == Sleeping {
			want = 1
		}
		if n != want {
			t.Errorf("%s has %d frames, want %d", s, n, want)
		}
	}
}

// At a custom scaling the icons are made from pictures of another size.
func TestNewIconsAtAnySize(t *testing.T) {
	for _, size := range []int{16, 17, 27, 80, 96} {
		ic, err := NewIcons(size, false)
		if err != nil {
			t.Fatalf("size %d: %v", size, err)
		}
		for _, s := range States {
			if got, want := len(ic.Frames(s)), len(frames(s)); got != want {
				t.Errorf("size %d, %s: %d icons, want %d", size, s, got, want)
			}
		}
		ic.Destroy()
	}
}

// The tick shows only when it's on, and the dot beside it is unchanged.
func TestWithTick(t *testing.T) {
	for _, size := range Sizes {
		for _, light := range []bool{false, true} {
			dot := Dot(Needs, false, light, size)
			for _, on := range []bool{false, true} {
				img := WithTick(dot, on, light)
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
					t.Errorf("size %d, on %v: something drawn = %v", size, on, ticked)
				}
			}
		}
	}
}

func TestBGRA(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 1, G: 2, B: 3, A: 255})
	img.SetNRGBA(1, 0, color.NRGBA{R: 9, G: 9, B: 9, A: 0}) // transparent: zeroed
	got := BGRA(img)
	want := []byte{3, 2, 1, 255, 0, 0, 0, 0}
	if string(got) != string(want) {
		t.Errorf("BGRA = %v, want %v", got, want)
	}
}
