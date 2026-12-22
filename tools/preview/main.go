// Command preview draws a sheet of every icon of Blip, for checking the art
// before they go into the tray. It's a developer tool, not shipped.
//
// Usage (from the repo root):
//
//	go run ./tools/preview                      writes dist/preview.png
//	go run ./tools/preview -art my-blip.png     preview custom art (with the dot)
//	go run ./tools/preview -o out.png
//
// Layout: two sections, one per ring color (light, then dark;
// only custom art's dot has a ring). Each section
// has a dark-taskbar band and a light-taskbar band. Each band has one column
// per picture: sleeping, done, stopped, working (bright, then dim), needs you
// (bright, then dim). In each column, the top row is the icon at actual size at 16, 20, 24,
// 32 and 48 px; below are the 16 and 24 px icons enlarged 8×.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"

	"github.com/RyanDBurke/blip/internal/art"
)

var (
	sizes    = []int{16, 20, 24, 32, 48} // tray icon sizes from 100% to 300% scaling
	enlarged = []int{16, 24}             // sizes also shown enlarged
	zoom     = 8

	darkBar  = color.NRGBA{0x20, 0x20, 0x20, 0xFF} // Windows 11 dark taskbar
	lightBar = color.NRGBA{0xF3, 0xF3, 0xF3, 0xFF} // Windows 11 light taskbar
	divider  = color.NRGBA{0x80, 0x80, 0x80, 0xFF}
)

const pad = 12

func main() {
	out := flag.String("o", filepath.Join("dist", "preview.png"), "output PNG file")
	artFile := flag.String("art", "", "custom PNG art to preview, drawn with the dot, instead of the built-in art")
	flag.Parse()

	if err := run(*out, *artFile); err != nil {
		fmt.Fprintln(os.Stderr, "preview:", err)
		os.Exit(1)
	}
	fmt.Println("wrote", *out)
}

func run(out, artFile string) error {
	var custom []*image.NRGBA // none: the built-in art
	if artFile != "" {
		b, err := os.ReadFile(artFile)
		if err != nil {
			return err
		}
		img, err := art.Decode(b)
		if err != nil {
			return err
		}
		custom = []*image.NRGBA{art.Trim(img)}
	}

	// One column per dot fill.
	type column struct {
		state art.State
		fill  color.NRGBA
	}
	var cols []column
	for _, s := range art.States {
		for _, f := range art.Frames(s) {
			cols = append(cols, column{s, f})
		}
	}

	colW := 0
	for _, s := range enlarged {
		colW += s*zoom + pad
	}
	rowActual := sizes[len(sizes)-1]
	bandH := pad + rowActual + pad + enlarged[len(enlarged)-1]*zoom + pad
	sheetW := pad + len(cols)*(colW+pad)
	rings := []color.NRGBA{art.LightRing, art.DarkRing}
	sheetH := len(rings)*(2*bandH+pad) + pad

	sheet := image.NewNRGBA(image.Rect(0, 0, sheetW, sheetH))
	draw.Draw(sheet, sheet.Bounds(), image.NewUniform(divider), image.Point{}, draw.Src)

	y := pad
	for _, ring := range rings {
		for _, bg := range []color.NRGBA{darkBar, lightBar} {
			band := image.Rect(0, y, sheetW, y+bandH)
			draw.Draw(sheet, band, image.NewUniform(bg), image.Point{}, draw.Src)
			for i, c := range cols {
				x0 := pad + i*(colW+pad)

				// Actual size, in a row, bottoms aligned.
				x := x0
				for _, s := range sizes {
					icon := art.RenderStyle(art.BlipOnColor, custom, s, c.state, c.fill, ring)
					at := image.Pt(x, y+pad+rowActual-s)
					draw.Draw(sheet, icon.Bounds().Add(at), icon, image.Point{}, draw.Over)
					x += s + pad/2
				}

				// Enlarged.
				x = x0
				for _, s := range enlarged {
					icon := art.RenderStyle(art.BlipOnColor, custom, s, c.state, c.fill, ring)
					at := image.Pt(x, y+pad+rowActual+pad)
					drawZoomed(sheet, icon, at, zoom)
					x += s*zoom + pad
				}
			}
			y += bandH
		}
		y += pad
	}

	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, sheet)
}

// drawZoomed draws img onto dst at `at`, each pixel as a zoom×zoom square.
func drawZoomed(dst *image.NRGBA, img *image.NRGBA, at image.Point, zoom int) {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			r := image.Rect(at.X+x*zoom, at.Y+y*zoom, at.X+(x+1)*zoom, at.Y+(y+1)*zoom)
			draw.Draw(dst, r, image.NewUniform(c), image.Point{}, draw.Over)
		}
	}
}
