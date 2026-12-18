package art

import (
	"image"
	"image/color"
	"image/draw"
	"math"
)

// Mark is what's drawn before a menu item's picture. Windows draws the picture
// in place of the item's own tick or bullet, so the picture has to include it
// (TODO_0082, TODO_0084).
type Mark int

const (
	NoMark Mark = iota // an empty space, so the pictures line up
	Tick               // the option is on
	Bullet             // the one option picked out of several
)

// RenderMarked draws a mark and then icon, each in a square of icon's height,
// so the result is twice as wide as icon. markColor should stand out on the
// menu, as RingFor does.
func RenderMarked(mark Mark, icon *image.NRGBA, markColor color.NRGBA) *image.NRGBA {
	size := icon.Bounds().Dy()
	img := image.NewNRGBA(image.Rect(0, 0, 2*size, size))
	switch mark {
	case Tick:
		paintShape(img, size, markColor, func(x, y float64) bool {
			const ax, ay, bx, by, cx, cy, half = 3.0, 8.5, 6.0, 11.5, 12.0, 5.0, 0.6
			return min(distance(x, y, ax, ay, bx, by), distance(x, y, bx, by, cx, cy)) <= half
		})
	case Bullet:
		paintShape(img, size, markColor, func(x, y float64) bool {
			return math.Hypot(x-8, y-8) <= 2
		})
	}
	draw.Draw(img, image.Rect(size, 0, 2*size, size), icon, icon.Bounds().Min, draw.Src)
	return img
}

// paintShape fills the points inside a shape, with smooth edges, in img's left
// size×size square. inside takes coordinates in 16ths of the square.
func paintShape(img *image.NRGBA, size int, c color.NRGBA, inside func(x, y float64) bool) {
	unit := 16 / float64(size)
	n := bigDotSamples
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
