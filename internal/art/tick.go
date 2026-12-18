package art

import (
	"image"
	"image/color"
	"image/draw"
	"math"
)

// RenderTickDot draws a tick (if on) and the big dot side by side, each in a
// size×size square, 2*size wide in all. Windows draws a menu item's picture
// in place of its tick, so one that needs both has the tick in the picture
// (TODO_0082). The tick is ringColor, which stands out on the menu.
func RenderTickDot(size int, on bool, fill, ringColor color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 2*size, size))
	if on {
		paintTick(img, size, ringColor)
	}
	draw.Draw(img, image.Rect(size, 0, 2*size, size), RenderBigDot(size, fill, ringColor), image.Point{}, draw.Src)
	return img
}

// paintTick draws a thin tick with smooth edges in img's left size×size square.
func paintTick(img *image.NRGBA, size int, c color.NRGBA) {
	// The tick's three points and half its line's width, in 16ths of size.
	const ax, ay, bx, by, cx, cy, half = 3.0, 8.5, 6.0, 11.5, 12.0, 5.0, 0.6
	unit := 16 / float64(size)
	n := bigDotSamples
	for y := range size {
		for x := range size {
			hits := 0
			for sy := range n {
				for sx := range n {
					px := (float64(x) + (float64(sx)+0.5)/float64(n)) * unit
					py := (float64(y) + (float64(sy)+0.5)/float64(n)) * unit
					if min(distance(px, py, ax, ay, bx, by), distance(px, py, bx, by, cx, cy)) <= half {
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
