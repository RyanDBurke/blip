package art

import (
	"image"
	"image/color"
)

// Style is how the tray icon looks (TODO_0065): just one large dot, the
// default (TODO_0071), or Blip with the state dot in the corner.
type Style int

const (
	DotOnly    Style = iota // one round dot filling the icon
	BlipAndDot              // Blip's art, the dot in the bottom-right corner
)

// RenderStyle draws one finished icon in the given style.
func RenderStyle(style Style, sources []*image.NRGBA, size int, fill, ringColor color.NRGBA) *image.NRGBA {
	if style == DotOnly {
		return RenderBigDot(size, fill, ringColor)
	}
	return Render(sources, size, fill, ringColor)
}

// bigDotSamples is how many sub-pixel samples per side RenderBigDot takes
// to smooth the circle's edges.
const bigDotSamples = 4

// RenderBigDot draws a size×size icon that is one round dot: fill inside a
// ring of ringColor, with a 1 px clear margin so it doesn't touch the
// neighbouring icons. The ring is about a twelfth of the size (at least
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
