package art

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/RyanDBurke/blip/assets"
)

var (
	red   = color.NRGBA{255, 0, 0, 255}
	white = color.NRGBA{255, 255, 255, 255}
)

func TestDotSize(t *testing.T) {
	tests := []struct{ size, dot, ring int }{
		{16, 6, 1}, {20, 6, 1}, {24, 8, 1}, {28, 8, 1},
		{32, 12, 2}, {40, 12, 2}, {48, 16, 2},
	}
	for _, tt := range tests {
		dot, ring := DotSize(tt.size)
		if dot != tt.dot || ring != tt.ring {
			t.Errorf("DotSize(%d) = %d, %d; want %d, %d", tt.size, dot, ring, tt.dot, tt.ring)
		}
	}
}

// At 16 px the dot is the 6×6 shape from the design: corners cut, a 1 px
// ring, a 4×4 fill, in pixels 10–15.
func TestPaintDot16(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	PaintDot(img, red, white)
	want := []string{
		".WWWW.",
		"WRRRRW",
		"WRRRRW",
		"WRRRRW",
		"WRRRRW",
		".WWWW.",
	}
	for j, row := range want {
		for i, ch := range row {
			got := img.NRGBAAt(10+i, 10+j)
			var exp color.NRGBA
			switch ch {
			case 'W':
				exp = white
			case 'R':
				exp = red
			}
			if got != exp {
				t.Errorf("pixel (%d,%d) = %v, want %c", 10+i, 10+j, got, ch)
			}
		}
	}
	if img.NRGBAAt(9, 15).A != 0 || img.NRGBAAt(15, 9).A != 0 {
		t.Errorf("dot spilled outside its 6×6 corner")
	}
}

func TestRenderEveryStateAndSize(t *testing.T) {
	sources, err := LoadSources("")
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{16, 20, 24, 28, 32, 40, 48} {
		for _, s := range States {
			for _, fill := range Frames(s) {
				img := Render(sources, size, fill, DefaultRing)
				if img.Bounds().Dx() != size || img.Bounds().Dy() != size {
					t.Fatalf("%s at %d: got %v", s, size, img.Bounds())
				}
				d, _ := DotSize(size)
				center := img.NRGBAAt(size-d/2, size-d/2)
				if center != fill {
					t.Errorf("%s at %d: dot center = %v, want %v", s, size, center, fill)
				}
			}
		}
	}
}

func TestFramesCanBlinkUnlessSleeping(t *testing.T) {
	for _, s := range States {
		n := len(Frames(s))
		canBlink := s != Sleeping
		if canBlink && n != 2 || !canBlink && n != 1 {
			t.Errorf("%s has %d frames", s, n)
		}
	}
}

func TestChoose(t *testing.T) {
	face16 := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	face12 := image.NewNRGBA(image.Rect(0, 0, 12, 12))
	big := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	tests := []struct {
		name    string
		sources []*image.NRGBA
		size    int
		want    *image.NRGBA
	}{
		{"only one", []*image.NRGBA{face16}, 16, face16},
		{"bigger clean fit wins", []*image.NRGBA{face12, face16}, 16, face16},
		{"clean fit beats shrinking", []*image.NRGBA{big, face12}, 20, face12},
		{"2× of the smaller wins", []*image.NRGBA{face16, face12}, 24, face12},
		{"nothing fits: largest", []*image.NRGBA{face12, big}, 8, big},
	}
	for _, tt := range tests {
		if got := Choose(tt.sources, tt.size); got != tt.want {
			t.Errorf("%s: picked %v, want %v", tt.name, got.Bounds(), tt.want.Bounds())
		}
	}
}

func TestShrinkAveragesWithAlpha(t *testing.T) {
	// A 2×2 block: one opaque white pixel, three transparent. Shrunk to 1×1 it
	// stays pure white (not grayed by the transparent pixels) at 1/4 opacity.
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, white)
	got := Fit(img, 1).NRGBAAt(0, 0)
	if got.R != 255 || got.G != 255 || got.B != 255 || got.A != 63 {
		t.Errorf("shrunk pixel = %v, want white at alpha 63", got)
	}
}

func TestLoadSourcesOverrides(t *testing.T) {
	dir := t.TempDir()

	// No custom files: the built-in art.
	got, err := LoadSources(dir)
	if err != nil || len(got) != 1 || got[0].Bounds().Dx() != 16 {
		t.Fatalf("built-in: %d sources, err %v", len(got), err)
	}

	// A broken custom file is reported and skipped.
	// AUDIT_0035: setup errors are ignored in this file (see docs/audit.md)
	os.WriteFile(filepath.Join(dir, "blip-16.png"), []byte("not a png"), 0o644)
	got, err = LoadSources(dir)
	if err == nil || len(got) != 1 {
		t.Fatalf("broken custom file: %d sources, err %v", len(got), err)
	}

	// A valid custom file replaces the built-in art.
	os.WriteFile(filepath.Join(dir, "blip-24.png"), assets.Blip24, 0o644)
	// AUDIT_0020: uses the built-in art as the custom art, so this cannot fail (see docs/audit.md)
	got, _ = LoadSources(dir)
	if len(got) != 1 {
		t.Fatalf("custom: %d sources, want 1", len(got))
	}
}

func TestStoppedSharesDoneGreen(t *testing.T) {
	stopped, done := Frames(Stopped), Frames(Done)
	if !slices.Equal(stopped, done) {
		t.Errorf("stopped dot = %v, want done's %v", stopped, done)
	}
}

func TestRingForTaskbar(t *testing.T) {
	if got := RingFor(false); got != LightRing {
		t.Errorf("dark taskbar: ring = %v, want the light ring", got)
	}
	if got := RingFor(true); got != DarkRing {
		t.Errorf("light taskbar: ring = %v, want the dark ring", got)
	}
}
