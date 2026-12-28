package main

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/RyanDBurke/blip/internal/art"
)

// blipArt is Blip without an outline: the original that both outlined pictures
// come from.
func blipArt(t *testing.T) *image.NRGBA {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("..", "..", "assets", "icons", "24", "blip.png"))
	if err != nil {
		t.Fatal(err)
	}
	img, err := art.Decode(src)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestTrimBlip(t *testing.T) {
	src := blipArt(t)
	if got := src.Bounds().Size(); got != image.Pt(24, 24) {
		t.Fatalf("source art is %v, want 24×24", got)
	}
	// The current art is a 16×16 face with a 4 px empty margin on every side.
	trimmed := trim(src)
	if got := trimmed.Bounds().Size(); got != image.Pt(16, 16) {
		t.Fatalf("trimmed art is %v, want 16×16", got)
	}
	if trimmed.NRGBAAt(0, 0) != src.NRGBAAt(4, 4) {
		t.Errorf("trimmed (0,0) should be source (4,4)")
	}
}

func TestTrimEmpty(t *testing.T) {
	empty := image.NewNRGBA(image.Rect(0, 0, 5, 5))
	if got := trim(empty).Bounds().Size(); got != image.Pt(0, 0) {
		t.Errorf("fully transparent image trimmed to %v, want 0×0", got)
	}
	if got := fit(trim(empty), 16).Bounds().Size(); got != image.Pt(16, 16) {
		t.Errorf("Fit of empty image is %v, want 16×16", got)
	}
}

// Fitting the trimmed 16×16 face into each tray icon size.
func TestFitBlip(t *testing.T) {
	src := blipArt(t)
	face := trim(src)
	tests := []struct {
		size   int
		scale  int // expected whole-number scale
		offset int // expected empty margin on each side
	}{
		{16, 1, 0}, // 100% scaling: pixel-perfect
		{20, 1, 2}, // 125%
		{24, 1, 4}, // 150%: same as the art as drawn
		{28, 1, 6}, // 175%
		{32, 2, 0}, // 200%
		{40, 2, 4}, // 250%
		{48, 3, 0}, // 300%
	}
	for _, tt := range tests {
		got := fit(face, tt.size)
		if got.Bounds().Size() != image.Pt(tt.size, tt.size) {
			t.Errorf("size %d: got %v", tt.size, got.Bounds().Size())
			continue
		}
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				want := face.NRGBAAt(x, y)
				for dy := 0; dy < tt.scale; dy++ {
					for dx := 0; dx < tt.scale; dx++ {
						px := got.NRGBAAt(tt.offset+x*tt.scale+dx, tt.offset+y*tt.scale+dy)
						if px != want {
							t.Fatalf("size %d: pixel for face (%d,%d) = %v, want %v", tt.size, x, y, px, want)
						}
					}
				}
			}
		}
	}

	// At 24 px the result is exactly the art as drawn.
	if got := fit(face, 24); string(got.Pix) != string(src.Pix) {
		t.Errorf("fit(face, 24) should equal the original 24×24 art")
	}
}

func TestFitShrinks(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 10, 5))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	got := fit(img, 4) // 10×5 shrinks to 4×2, centered vertically
	if got.NRGBAAt(0, 1).A != 255 || got.NRGBAAt(3, 2).A != 255 {
		t.Errorf("shrunk image should fill rows 1–2")
	}
	if got.NRGBAAt(0, 0).A != 0 || got.NRGBAAt(0, 3).A != 0 {
		t.Errorf("rows 0 and 3 should stay transparent")
	}
}

func TestShrinkAveragesWithAlpha(t *testing.T) {
	// A 2×2 block: one opaque white pixel, three transparent. Shrunk to 1×1 it
	// stays pure white (not grayed by the transparent pixels) at 1/4 opacity.
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, white)
	got := fit(img, 1).NRGBAAt(0, 0)
	if got.R != 255 || got.G != 255 || got.B != 255 || got.A != 63 {
		t.Errorf("shrunk pixel = %v, want white at alpha 63", got)
	}
}
