// Package art turns Blip's PNG art into Windows tray icons.
package art

import (
	"bytes"
	"fmt"
	"image"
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
// It uses the largest whole-number scale that fits (1×, 2×, 3×…), copying
// pixels without blending so pixel art stays sharp. If img is bigger than the
// square, it shrinks by skipping pixels as a stopgap.
//
// TODO022: shrink smoothly instead of skipping pixels.
func Fit(img *image.NRGBA, size int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w == 0 || h == 0 || size <= 0 {
		return out
	}

	// Scaled width and height.
	var dw, dh int
	if scale := min(size/w, size/h); scale >= 1 {
		dw, dh = w*scale, h*scale
	} else if w >= h {
		dw, dh = size, max(1, h*size/w)
	} else {
		dw, dh = max(1, w*size/h), size
	}

	// Each output pixel copies the source pixel it lands on (nearest neighbor).
	offX, offY := (size-dw)/2, (size-dh)/2
	ib := img.Bounds()
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			c := img.NRGBAAt(ib.Min.X+x*w/dw, ib.Min.Y+y*h/dh)
			out.SetNRGBA(offX+x, offY+y, c)
		}
	}
	return out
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
