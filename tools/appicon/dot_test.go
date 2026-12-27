package main

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/RyanDBurke/blip/internal/art"
)

// The committed pictures are the ones this tool draws, no more and no fewer. If
// this fails, rerun it (go run ./tools/appicon) and commit assets/icons/dot. It
// compares pixels, as another version of Go may compress the files differently.
func TestCommittedDots(t *testing.T) {
	dir := filepath.Join("..", "..", dotsDir)
	sizes, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(sizes) != len(art.Sizes) {
		t.Errorf("%d folders in %s, want %d", len(sizes), dir, len(art.Sizes))
	}
	for _, size := range art.Sizes {
		sizeDir := filepath.Join(dir, strconv.Itoa(size))
		files, err := os.ReadDir(sizeDir)
		if err != nil {
			t.Error(err)
			continue
		}
		want := dotPictures(size)
		if len(files) != len(want) {
			t.Errorf("%d files in %s, want %d", len(files), sizeDir, len(want))
		}
		for name, img := range want {
			b, err := os.ReadFile(filepath.Join(sizeDir, name))
			if err != nil {
				t.Error(err)
				continue
			}
			got, err := art.Decode(b)
			if err != nil {
				t.Errorf("%d/%s: %v", size, name, err)
				continue
			}
			if got.Bounds() != img.Bounds() || string(got.Pix) != string(img.Pix) {
				t.Errorf("%d/%s isn't what the tool draws", size, name)
			}
		}
	}
}

// Every dot is round and centered, inside a clear 1 px margin.
func TestDrawDot(t *testing.T) {
	for _, size := range art.Sizes {
		for name, fill := range fills {
			img := drawDot(size, fill, lightRing)
			for _, p := range [][2]int{{0, 0}, {size - 1, 0}, {0, size - 1}, {size - 1, size - 1}, {size / 2, 0}, {0, size / 2}} {
				if a := img.NRGBAAt(p[0], p[1]).A; a != 0 {
					t.Errorf("%s at %d: pixel %v alpha %d, want clear", name, size, p, a)
				}
			}
			for y := range size {
				for x := range size {
					a := img.NRGBAAt(x, y)
					if a != img.NRGBAAt(size-1-x, y) || a != img.NRGBAAt(x, size-1-y) {
						t.Fatalf("%s at %d: not symmetric at (%d,%d)", name, size, x, y)
					}
				}
			}
		}
	}
}

// Two dots fill the same square as one, inside the same clear margin, with the
// front one whole and enough of the back one showing to see its color.
func TestDrawPair(t *testing.T) {
	front, back := fills["green"], fills["yellow"]
	for _, size := range art.Sizes {
		img := drawPair(size, front, back, lightRing)
		var left, top, right, bottom bool // whether the dots reach each margin
		nFront, nBack := 0, 0
		for i := range size {
			for _, p := range [][2]int{{i, 0}, {i, size - 1}, {0, i}, {size - 1, i}} {
				if a := img.NRGBAAt(p[0], p[1]).A; a != 0 {
					t.Errorf("%d px: pixel %v alpha %d, want clear", size, p, a)
				}
			}
			left = left || img.NRGBAAt(1, i).A > 0
			right = right || img.NRGBAAt(size-2, i).A > 0
			top = top || img.NRGBAAt(i, 1).A > 0
			bottom = bottom || img.NRGBAAt(i, size-2).A > 0
			for j := range size {
				switch img.NRGBAAt(i, j) {
				case front:
					nFront++
				case back:
					nBack++
				}
			}
		}
		if !left || !top || !right || !bottom {
			t.Errorf("%d px: doesn't fill the square", size)
		}
		// The front dot's middle is about 6 of 16 across and 10 down.
		if got := img.NRGBAAt(size*6/16, size*10/16); got != front {
			t.Errorf("%d px: front dot is %v, want %v", size, got, front)
		}
		// The front dot leads, but the back one isn't just a sliver.
		if share := float64(nBack) / float64(nFront); share < 0.6 || share >= 1 {
			t.Errorf("%d px: %d pixels of the back dot's color to %d of the front one's", size, nBack, nFront)
		}
	}
}

func TestDrawDotSmoothEdges(t *testing.T) {
	// Some edge pixels are partly transparent, so the circle isn't jagged.
	img := drawDot(16, red, white)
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

var (
	red   = color.NRGBA{255, 0, 0, 255}
	white = color.NRGBA{255, 255, 255, 255}
)

func TestCornerSize(t *testing.T) {
	tests := []struct{ size, dot, ring int }{
		{16, 6, 1}, {20, 6, 1}, {24, 8, 1}, {28, 8, 1},
		{32, 12, 2}, {40, 12, 2}, {48, 16, 2},
	}
	for _, tt := range tests {
		dot, ring := cornerSize(tt.size)
		if dot != tt.dot || ring != tt.ring {
			t.Errorf("cornerSize(%d) = %d, %d; want %d, %d", tt.size, dot, ring, tt.dot, tt.ring)
		}
	}
}

// At 16 px the dot is the 6×6 shape from the design: corners cut, a 1 px
// ring, a 4×4 fill, in pixels 10–15.
func TestPaintCorner16(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	paintCorner(img, red, white)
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
