package art

import (
	"image"
	"image/color"
	"testing"

	"github.com/RyanDBurke/blip/assets"
)

func blip(t *testing.T) *image.NRGBA {
	t.Helper()
	img, err := Decode(assets.Blip24)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestTrimBlip(t *testing.T) {
	src := blip(t)
	if got := src.Bounds().Size(); got != image.Pt(24, 24) {
		t.Fatalf("source art is %v, want 24×24", got)
	}
	// The current art is a 16×16 face with a 4 px empty margin on every side.
	trimmed := Trim(src)
	if got := trimmed.Bounds().Size(); got != image.Pt(16, 16) {
		t.Fatalf("trimmed art is %v, want 16×16", got)
	}
	if trimmed.NRGBAAt(0, 0) != src.NRGBAAt(4, 4) {
		t.Errorf("trimmed (0,0) should be source (4,4)")
	}
}

func TestTrimEmpty(t *testing.T) {
	empty := image.NewNRGBA(image.Rect(0, 0, 5, 5))
	if got := Trim(empty).Bounds().Size(); got != image.Pt(0, 0) {
		t.Errorf("fully transparent image trimmed to %v, want 0×0", got)
	}
	if got := Fit(Trim(empty), 16).Bounds().Size(); got != image.Pt(16, 16) {
		t.Errorf("Fit of empty image is %v, want 16×16", got)
	}
}

// Fitting the trimmed 16×16 face into each tray icon size.
func TestFitBlip(t *testing.T) {
	src := blip(t)
	face := Trim(src)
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
		got := Fit(face, tt.size)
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
	if got := Fit(face, 24); string(got.Pix) != string(src.Pix) {
		t.Errorf("Fit(face, 24) should equal the original 24×24 art")
	}
}

func TestFitShrinks(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 10, 5))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	got := Fit(img, 4) // 10×5 shrinks to 4×2, centered vertically
	if got.NRGBAAt(0, 1).A != 255 || got.NRGBAAt(3, 2).A != 255 {
		t.Errorf("shrunk image should fill rows 1–2")
	}
	if got.NRGBAAt(0, 0).A != 0 || got.NRGBAAt(0, 3).A != 0 {
		t.Errorf("rows 0 and 3 should stay transparent")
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
