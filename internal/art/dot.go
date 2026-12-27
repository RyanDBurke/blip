// Package art picks Blip's ready-made dot pictures (assets/icons/dot) and makes
// Windows tray icons of them. It draws nothing itself: tools/appicon makes the
// pictures.
package art

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/png"

	"github.com/RyanDBurke/blip/assets"
)

// Sizes are the sizes the pictures come in: what Windows asks for at its usual
// display scalings, 100% to 500%.
var Sizes = []int{16, 20, 24, 28, 32, 36, 40, 48, 56, 64, 72, 80}

// nearest is the size in Sizes closest to size, which can be any number of
// pixels at a custom scaling. Halfway between two it's the bigger, since
// shrinking a picture looks better than stretching it.
func nearest(size int) int {
	best := Sizes[0]
	for _, s := range Sizes {
		if abs(s-size) <= abs(best-size) {
			best = s
		}
	}
	return best
}

func abs(n int) int {
	return max(n, -n)
}

// Dot is the dot for a state, to show on a light or dark background: bright, or
// the dim frame it blinks with. Sleeping never blinks, so it has no dim frame.
//
// The picture is the nearest one there is to size, so use its own bounds.
func Dot(s State, dim, light bool, size int) *image.NRGBA {
	return Dots{Front: s}.Picture(dim, false, light, size)
}

// Dots is what a tray icon shows: one dot, or two overlapping ones when it
// stands for several sessions.
type Dots struct {
	Front State
	Two   bool
	Back  State // the dot behind, if there are Two
}

// Picture is d on a light or dark background, each dot bright or dim. Like
// Dot's, it's the nearest one there is to size.
func (d Dots) Picture(frontDim, backDim, light bool, size int) *image.NRGBA {
	return picture(d.name(frontDim, backDim), light, size)
}

// name is d's picture, as the files name it, e.g. "green-over-yellow-dim".
func (d Dots) name(frontDim, backDim bool) string {
	name := func(s State, dim bool) string {
		if dim {
			return s.color() + "-dim"
		}
		return s.color()
	}
	if !d.Two {
		return name(d.Front, frontDim)
	}
	return name(d.Front, frontDim) + "-over-" + name(d.Back, backDim)
}

// WithTick is dot with a tick before it, or an empty space if on is false, so
// it's twice as wide. Windows draws a menu item's picture in place of the item's
// own tick, so the picture has to include it.
func WithTick(dot *image.NRGBA, on, light bool) *image.NRGBA {
	size := dot.Bounds().Dy()
	img := image.NewNRGBA(image.Rect(0, 0, 2*size, size))
	if on {
		paste(img, 0, picture("tick", light, size))
	}
	paste(img, size, dot)
	return img
}

// paste copies src into dst, x pixels from its left.
func paste(dst *image.NRGBA, x int, src *image.NRGBA) {
	draw.Draw(dst, src.Bounds().Add(image.Pt(x, 0)), src, image.Point{}, draw.Src)
}

// picture loads one ready-made picture. Only a broken build can be missing one
// (a test checks), so that panics.
func picture(name string, light bool, size int) *image.NRGBA {
	on := "dark"
	if light {
		on = "light"
	}
	path := fmt.Sprintf("icons/dot/%d/%s-on-%s.png", nearest(size), name, on)
	b, err := assets.Dots.ReadFile(path)
	if err != nil {
		panic(fmt.Sprintf("built-in art: %v", err))
	}
	img, err := Decode(b)
	if err != nil {
		panic(fmt.Sprintf("built-in art: %s: %v", path, err))
	}
	return img
}

// Decode reads PNG bytes into an NRGBA image (8-bit color, straight alpha).
func Decode(pngBytes []byte) (*image.NRGBA, error) {
	src, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return nil, fmt.Errorf("decode png: %w", err)
	}
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst, nil
}

// BGRA returns img's pixels, top row first, as blue, green, red, alpha bytes:
// the layout Windows icons use.
func BGRA(img *image.NRGBA) []byte {
	b := img.Bounds()
	out := make([]byte, 0, b.Dx()*b.Dy()*4)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			if c.A == 0 {
				out = append(out, 0, 0, 0, 0)
				continue
			}
			out = append(out, c.B, c.G, c.R, c.A)
		}
	}
	return out
}
