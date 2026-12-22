package art

import (
	"fmt"
	"image"
	"image/color"

	"github.com/RyanDBurke/blip/assets"
)

// Style is how the tray icon looks: just one large dot, the
// default, or Blip on a square of the state's color.
type Style int

const (
	DotOnly     Style = iota // one round dot filling the icon
	BlipOnColor              // Blip, with the state's color behind him
)

// RenderStyle draws one finished icon in the given style: state s, with fill
// one of its Frames.
//
// Custom art has no colored versions, so with any, BlipOnColor draws that with
// the state dot in the corner instead.
func RenderStyle(style Style, custom []*image.NRGBA, size int, s State, fill, ringColor color.NRGBA) *image.NRGBA {
	switch {
	case style == DotOnly:
		return RenderBigDot(size, fill, ringColor)
	case len(custom) > 0:
		return Render(custom, size, fill, ringColor)
	}
	return RenderOnColor(size, s, fill)
}

// onColor is Blip on each state's bright color. Sleeping has no art of its own:
// it's done's, with the background changed to gray.
var onColor = map[State]*image.NRGBA{
	Sleeping: mustDecode(assets.BlipGreen24),
	Done:     mustDecode(assets.BlipGreen24),
	Stopped:  mustDecode(assets.BlipGreen24),
	Working:  mustDecode(assets.BlipYellow24),
	Needs:    mustDecode(assets.BlipRed24),
}

// mustDecode is Decode for the built-in art, which only a broken build can
// make unreadable.
func mustDecode(pngBytes []byte) *image.NRGBA {
	img, err := Decode(pngBytes)
	if err != nil {
		panic(fmt.Sprintf("built-in art: %v", err))
	}
	return img
}

// RenderOnColor draws Blip on a size×size square of fill, using the art for s.
// The art's background is every pixel of its top-left corner's color; changing
// it to fill makes the dim frames and Sleeping's gray. The picture always
// fills the icon: sharp at 24 and 48 px, a little blended at other sizes.
func RenderOnColor(size int, s State, fill color.NRGBA) *image.NRGBA {
	src := onColor[s]
	b := src.Bounds()
	img := image.NewNRGBA(b)
	background := src.NRGBAAt(b.Min.X, b.Min.Y)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := src.NRGBAAt(x, y)
			if c == background {
				c = fill
			}
			img.SetNRGBA(x, y, c)
		}
	}
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	shrink(img, out, out.Bounds())
	return out
}

// bigDotSamples is how many sub-pixel samples per side RenderBigDot takes
// to smooth the circle's edges.
const bigDotSamples = 4

// RenderBigDot draws a size×size icon that is one round dot: fill inside a
// ring of ringColor, with a 1 px clear margin so it doesn't touch the
// neighboring icons. The ring is about a twelfth of the size (at least
// 1 px), so it separates the dot from the taskbar as the corner dot's does.
// Edge pixels are partly transparent, so the circle looks round at 16 px.
func RenderBigDot(size int, fill, ringColor color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	if size < 4 {
		return img
	}
	c := float64(size) / 2
	outer := c - 1 // radius, inside the 1 px margin
	ring := max(1, float64(size)/12)
	inner := outer - ring
	n := bigDotSamples
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var inRing, inFill int
			for sy := 0; sy < n; sy++ {
				for sx := 0; sx < n; sx++ {
					dx := float64(x) + (float64(sx)+0.5)/float64(n) - c
					dy := float64(y) + (float64(sy)+0.5)/float64(n) - c
					d2 := dx*dx + dy*dy
					switch {
					case d2 <= inner*inner:
						inFill++
					case d2 <= outer*outer:
						inRing++
					}
				}
			}
			if inRing+inFill == 0 {
				continue
			}
			img.SetNRGBA(x, y, mix(fill, inFill, ringColor, inRing, n*n))
		}
	}
	return img
}

// mix blends a (seen in na samples) and b (in nb) out of total samples into
// one pixel; samples outside both are transparent.
func mix(a color.NRGBA, na int, b color.NRGBA, nb int, total int) color.NRGBA {
	covered := na + nb
	ch := func(x, y uint8) uint8 {
		return uint8((int(x)*na + int(y)*nb + covered/2) / covered)
	}
	return color.NRGBA{
		R: ch(a.R, b.R),
		G: ch(a.G, b.G),
		B: ch(a.B, b.B),
		A: uint8((255*covered + total/2) / total),
	}
}
