// Package art turns Blip's PNG art into Windows tray icons.
package art

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
)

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

// Trim returns the smallest part of img that contains every pixel that isn't
// fully transparent. A fully transparent image trims to 0×0.
func Trim(img *image.NRGBA) *image.NRGBA {
	b := img.Bounds()
	minX, minY, maxX, maxY := b.Max.X, b.Max.Y, b.Min.X-1, b.Min.Y-1
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.NRGBAAt(x, y).A == 0 {
				continue
			}
			minX, maxX = min(minX, x), max(maxX, x)
			minY, maxY = min(minY, y), max(maxY, y)
		}
	}
	if maxX < minX {
		return image.NewNRGBA(image.Rect(0, 0, 0, 0))
	}
	out := image.NewNRGBA(image.Rect(0, 0, maxX-minX+1, maxY-minY+1))
	draw.Draw(out, out.Bounds(), img, image.Pt(minX, minY), draw.Src)
	return out
}

// Fit places img centered on a transparent size×size square.
//
// If img fits at a whole-number scale (1×, 2×, 3×…), it uses the largest one,
// copying pixels without blending so pixel art stays sharp. If img is bigger
// than the square, it shrinks smoothly by averaging pixels instead.
func Fit(img *image.NRGBA, size int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w == 0 || h == 0 || size <= 0 {
		return out
	}

	if scale := min(size/w, size/h); scale >= 1 {
		dw, dh := w*scale, h*scale
		offX, offY := (size-dw)/2, (size-dh)/2
		ib := img.Bounds()
		// Each output pixel copies the source pixel it lands on (nearest neighbor).
		for y := 0; y < dh; y++ {
			for x := 0; x < dw; x++ {
				out.SetNRGBA(offX+x, offY+y, img.NRGBAAt(ib.Min.X+x/scale, ib.Min.Y+y/scale))
			}
		}
		return out
	}

	// Too big: shrink to fit, keeping the aspect ratio.
	dw, dh := size, max(1, h*size/w)
	if h > w {
		dw, dh = max(1, w*size/h), size
	}
	shrink(img, out, image.Rect((size-dw)/2, (size-dh)/2, (size-dw)/2+dw, (size-dh)/2+dh))
	return out
}

// shrink averages img down into the rectangle r of out (a box filter): every
// source pixel is added to the output pixel it falls in, then each output
// pixel takes the average. Colors are weighted by alpha so transparent pixels
// don't darken the edges.
func shrink(img, out *image.NRGBA, r image.Rectangle) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	dw, dh := r.Dx(), r.Dy()
	type sum struct{ r, g, b, a, n uint32 }
	sums := make([]sum, dw*dh)
	ib := img.Bounds()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := img.NRGBAAt(ib.Min.X+x, ib.Min.Y+y)
			s := &sums[(y*dh/h)*dw+x*dw/w]
			a := uint32(c.A)
			s.r += uint32(c.R) * a
			s.g += uint32(c.G) * a
			s.b += uint32(c.B) * a
			s.a += a
			s.n++
		}
	}
	for i, s := range sums {
		if s.n == 0 || s.a == 0 {
			continue
		}
		out.SetNRGBA(r.Min.X+i%dw, r.Min.Y+i/dw, color.NRGBA{
			R: uint8(s.r / s.a), G: uint8(s.g / s.a), B: uint8(s.b / s.a), A: uint8(s.a / s.n),
		})
	}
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
