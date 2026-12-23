package main

import (
	"image"
	"image/color"
	"math"
)

// Dot fill colors, by the names the picture files use. Green, yellow and red
// each have a bright and a dim frame, so their dots can blink; the tray decides
// which ones do.
var fills = map[string]color.NRGBA{
	"gray":       {0x9E, 0x9E, 0x9E, 0xFF},
	"green":      {0x43, 0xC0, 0x5A, 0xFF},
	"green-dim":  {0x21, 0x60, 0x2D, 0xFF}, // about half as bright
	"yellow":     {0xFF, 0xC4, 0x1A, 0xFF},
	"yellow-dim": {0x8F, 0x6A, 0x00, 0xFF},
	"red":        {0xF2, 0x3F, 0x3F, 0xFF},
	"red-dim":    {0x7A, 0x1C, 0x1C, 0xFF},
}

// Ring colors around a dot, which separate it from what's behind it. The menus'
// ticks use them too.
var (
	lightRing = color.NRGBA{0xF5, 0xF5, 0xF5, 0xFF}
	darkRing  = color.NRGBA{0x10, 0x10, 0x10, 0xFF}
)

// A background is what a picture is made to stand out against: a dark or light
// taskbar, menu or web page.
type background struct {
	name string // as the picture files name it
	ring color.NRGBA
}

var backgrounds = []background{{"dark", lightRing}, {"light", darkRing}}

// dotPictures draws every picture the tray and its menus use at one size, by
// file name.
func dotPictures(size int) map[string]*image.NRGBA {
	pictures := map[string]*image.NRGBA{}
	for _, bg := range backgrounds {
		for name, fill := range fills {
			pictures[name+"-on-"+bg.name+".png"] = drawDot(size, fill, bg.ring)
		}
		pictures["tick-on-"+bg.name+".png"] = drawTick(size, bg.ring)
	}
	return pictures
}

// samples is how many points per side of each pixel are checked, to smooth a
// shape's edges.
const samples = 4

// drawDot draws a size×size icon that is one round dot: fill inside a
// ring of ringColor, with a 1 px clear margin so it doesn't touch the
// neighboring icons. The ring is about a twelfth of the size (at least
// 1 px), so it separates the dot from the taskbar as the corner dot's does.
// Edge pixels are partly transparent, so the circle looks round at 16 px.
func drawDot(size int, fill, ringColor color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	if size < 4 {
		return img
	}
	c := float64(size) / 2
	outer := c - 1 // radius, inside the 1 px margin
	ring := max(1, float64(size)/12)
	inner := outer - ring
	n := samples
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

// drawTick draws the tick shown beside a menu item that's on.
func drawTick(size int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	paintShape(img, size, c, func(x, y float64) bool {
		const ax, ay, bx, by, cx, cy, half = 3.0, 8.5, 6.0, 11.5, 12.0, 5.0, 0.6
		return min(distance(x, y, ax, ay, bx, by), distance(x, y, bx, by, cx, cy)) <= half
	})
	return img
}

// paintShape fills the points inside a shape, with smooth edges, in a
// size×size img. inside takes coordinates in 16ths of the square.
func paintShape(img *image.NRGBA, size int, c color.NRGBA, inside func(x, y float64) bool) {
	unit := 16 / float64(size)
	n := samples
	for y := range size {
		for x := range size {
			hits := 0
			for sy := range n {
				for sx := range n {
					if inside((float64(x)+(float64(sx)+0.5)/float64(n))*unit, (float64(y)+(float64(sy)+0.5)/float64(n))*unit) {
						hits++
					}
				}
			}
			if hits > 0 {
				img.SetNRGBA(x, y, color.NRGBA{c.R, c.G, c.B, uint8(255 * hits / (n * n))})
			}
		}
	}
}

// distance is how far point p is from the line segment a–b.
func distance(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	t := ((px-ax)*dx + (py-ay)*dy) / (dx*dx + dy*dy)
	t = max(0, min(1, t))
	return math.Hypot(px-(ax+t*dx), py-(ay+t*dy))
}

// cornerSize returns the corner dot's width (it's square) and its ring
// thickness for a picture of the given size: 6 px at 16–23, 8 px at 24–31, then
// those doubled.
func cornerSize(size int) (dot, ring int) {
	switch {
	case size >= 48:
		return 16, 2
	case size >= 32:
		return 12, 2
	case size >= 24:
		return 8, 1
	}
	return 6, 1
}

// paintCorner paints a small dot into img's bottom-right corner: a ring of
// ringColor around fill, with the corners left unpainted so it reads as round.
func paintCorner(img *image.NRGBA, fill, ringColor color.NRGBA) {
	b := img.Bounds()
	d, ring := cornerSize(min(b.Dx(), b.Dy()))
	x0, y0 := b.Max.X-d, b.Max.Y-d
	for j := 0; j < d; j++ {
		for i := 0; i < d; i++ {
			edgeX := i < ring || i >= d-ring
			edgeY := j < ring || j >= d-ring
			switch {
			case edgeX && edgeY:
				// corner: leave whatever is underneath
			case edgeX || edgeY:
				img.SetNRGBA(x0+i, y0+j, ringColor)
			default:
				img.SetNRGBA(x0+i, y0+j, fill)
			}
		}
	}
}
