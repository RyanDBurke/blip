// Command appicon makes Blip's pictures: the dots and ticks the tray and its
// menus show, the program icon Explorer and Task Manager show for blip.exe and
// blip-tray.exe, and the README's animated Blip. It's a developer tool, not
// shipped.
//
// The dots (assets/icons/dot/<size>/) are drawn at every size in art.Sizes, once
// with a light ring (*-on-dark) and once with a dark one (*-on-light). They're
// built into blip-tray, which draws nothing itself. The README's dots are the
// 48 px ones.
//
// The program icon is Blip with a white outline and no dot, so his black coat
// shows on dark backgrounds. It's made at every size Windows asks for, enlarged
// by whole pixels so pixel art stays sharp instead of blurring. There are two
// pieces of art, because one can't fill every size that way: a small one for
// 16, 32, 48 and 64 px (assets/icons/16/blip-outline.png), and one with more
// detail for the rest (assets/icons/24/blip-outline.png).
//
// The README's animated Blip (docs/readme-images/blip-*.gif) is
// assets/icons/24/blip-outline.png (Blip with a 1 px white outline) with a
// blinking green dot, enlarged because GitHub would blur 24 px art. It's made
// twice: blip-dark.gif with light outlines, for GitHub's dark mode, and
// blip-light.gif with black ones, for its light mode.
//
// Rerun these steps whenever the art or the dot colors change, and commit
// assets/icons/dot/, docs/readme-images/ and the .syso files (from the repo
// root):
//
//	go run ./tools/appicon
//	go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64,arm64 --manifest none --icon dist/blip.ico --out cmd/blip/rsrc
//	go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64,arm64 --manifest none --icon dist/blip.ico --out cmd/blip-tray/rsrc
//
// The first writes the pictures and dist/blip.ico (gitignored). go-winres turns
// that into rsrc_windows_<arch>.syso files, which `go build` links in by itself.
// It's run by version, not listed in go.mod: it's never part of Blip's programs.
//
// Icon only: no version info or description. Windows shows a description
// only with a version baked in, which would go stale unless go-winres ran in
// every build. --manifest none because DPI awareness is set in code.
package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"strconv"

	"github.com/RyanDBurke/blip/internal/art"
)

// sizes are the icon sizes Explorer, the taskbar and Task Manager use from
// 100% to 300% scaling.
var sizes = []int{16, 20, 24, 28, 32, 40, 48, 64, 96, 128, 256}

var (
	// dotsDir holds the dots and ticks built into blip-tray (package assets).
	dotsDir = filepath.Join("assets", "icons", "dot")

	// outlined is Blip with a 1 px white outline, 18×18 in a 24×24 picture. The
	// README's animated Blip and most sizes of the program icon use it.
	outlined = filepath.Join("assets", "icons", "24", "blip-outline.png")

	// outlinedSmall is Blip with a 1 px white outline, 16×16 in all: his face
	// has two fewer rows and columns, to make room.
	outlinedSmall = filepath.Join("assets", "icons", "16", "blip-outline.png")

	// readmeDir holds the README's own pictures, committed with the repo.
	readmeDir = filepath.Join("docs", "readme-images")
)

func main() {
	out := flag.String("o", filepath.Join("dist", "blip.ico"), "output .ico file")
	flag.Parse()
	if err := run(*out); err != nil {
		fmt.Fprintln(os.Stderr, "appicon:", err)
		os.Exit(1)
	}
}

func run(out string) error {
	if err := writeDots(); err != nil {
		return err
	}
	if err := writeIcon(out); err != nil {
		return err
	}
	// The README's top picture, for each of GitHub's two color modes. Its
	// <picture> tag shows the one whose outline stands out.
	for _, bg := range backgrounds {
		if err := readmeAnimation(bg); err != nil {
			return err
		}
	}
	return nil
}

// writeDots writes the tray's and menus' pictures, at every size.
func writeDots() error {
	for _, size := range art.Sizes {
		for name, img := range dotPictures(size) {
			// Built into blip-tray, so as small as they go.
			var b bytes.Buffer
			encoder := png.Encoder{CompressionLevel: png.BestCompression}
			if err := encoder.Encode(&b, img); err != nil {
				return err
			}
			if err := saveFile(filepath.Join(dotsDir, strconv.Itoa(size), name), b.Bytes()); err != nil {
				return err
			}
		}
	}
	fmt.Println("wrote the dots and ticks in", dotsDir)
	return nil
}

// iconPicture draws the program icon at one size, from Blip's two pieces of art.
func iconPicture(full, small *image.NRGBA, size int) *image.NRGBA {
	switch size {
	case 16, 32, 48, 64:
		// The full art is 18 px wide, so here it would blur (at 16 px) or leave
		// Blip much smaller than the icon: 18 px wide at 32, and 36 at 48.
		return fit(trim(small), size)
	}
	return fit(trim(full), size)
}

// readArt reads a picture of Blip.
func readArt(path string) (*image.NRGBA, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	img, err := art.Decode(src)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return img, nil
}

// writeIcon writes the program icon: Blip at each of sizes.
func writeIcon(out string) error {
	full, err := readArt(outlined)
	if err != nil {
		return err
	}
	small, err := readArt(outlinedSmall)
	if err != nil {
		return err
	}

	// One PNG per size.
	var images [][]byte
	for _, size := range sizes {
		var b bytes.Buffer
		if err := png.Encode(&b, iconPicture(full, small, size)); err != nil {
			return fmt.Errorf("encode %d px: %w", size, err)
		}
		images = append(images, b.Bytes())
	}
	return writeFile(out, ico(sizes, images))
}

// The top of the README: outlined Blip with done's green dot,
// blinking between its bright and dim frames, looping forever. It's
// saved at twice the size the README shows it (192 px).
const (
	readmeGIF      = "blip" // blip-light.gif and blip-dark.gif
	readmeGIFScale = 16     // 24 px × 16
	// readmeFrameMs blinks 10% less often than the tray's 500 ms frames:
	// 555.6 ms, rounded to GIF's hundredths of a second.
	readmeFrameMs = 560
)

// darkenOutline turns the white outline of outlined's art black, for a light
// page. The outline is the white reached from outside Blip; the whites of his
// eyes are inside him, so they stay white.
func darkenOutline(img *image.NRGBA) {
	white := color.NRGBA{0xFF, 0xFF, 0xFF, 0xFF}
	// Spread in from the transparent pixels, through white ones only.
	var next []image.Point
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.NRGBAAt(x, y).A == 0 {
				next = append(next, image.Pt(x, y))
			}
		}
	}
	for len(next) > 0 {
		p := next[len(next)-1]
		next = next[:len(next)-1]
		for _, d := range []image.Point{{X: -1}, {X: 1}, {Y: -1}, {Y: 1}} {
			q := p.Add(d)
			if img.NRGBAAt(q.X, q.Y) == white {
				img.SetNRGBA(q.X, q.Y, darkRing)
				next = append(next, q)
			}
		}
	}
}

// readmeAnimation writes the README's top picture for one color mode: a bright
// frame, then a dim one.
func readmeAnimation(bg background) error {
	src, err := os.ReadFile(outlined)
	if err != nil {
		return err
	}
	var frames []*image.NRGBA
	for _, fill := range []color.NRGBA{fills["green"], fills["green-dim"]} {
		icon, err := art.Decode(src) // a fresh copy: paintCorner draws in place
		if err != nil {
			return fmt.Errorf("%s: %w", outlined, err)
		}
		if bg.name == "light" {
			darkenOutline(icon)
		}
		paintCorner(icon, fill, bg.ring)
		frames = append(frames, enlarge(icon, readmeGIFScale))
	}
	g, err := animate(frames, readmeFrameMs)
	if err != nil {
		return fmt.Errorf("%s: %w", readmeGIF, err)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		return err
	}
	return writeFile(filepath.Join(readmeDir, readmeGIF+"-"+bg.name+".gif"), b.Bytes())
}

// animate turns frames into a GIF that loops forever, showing each frame for
// ms milliseconds. A GIF has one fully transparent color and at most 256
// colors in all, which pixel art like Blip's fits exactly; rather than change
// the art to fit, animate fails on a partly transparent pixel or a 256th
// opaque color.
func animate(frames []*image.NRGBA, ms int) (*gif.GIF, error) {
	palette := color.Palette{color.NRGBA{}} // index 0 is the transparent color
	index := map[color.NRGBA]uint8{{}: 0}
	g := &gif.GIF{LoopCount: 0} // 0 loops forever
	for _, f := range frames {
		b := f.Bounds()
		p := image.NewPaletted(b, nil)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				c := f.NRGBAAt(x, y)
				switch c.A {
				case 0:
					c = color.NRGBA{}
				case 0xFF:
				default:
					return nil, fmt.Errorf("pixel (%d,%d) is partly transparent", x, y)
				}
				i, ok := index[c]
				if !ok {
					if len(palette) == 256 {
						return nil, errors.New("more than 255 colors")
					}
					i = uint8(len(palette))
					index[c] = i
					palette = append(palette, c)
				}
				p.SetColorIndex(x, y, i)
			}
		}
		g.Image = append(g.Image, p)
		g.Delay = append(g.Delay, ms/10) // GIF delays are in hundredths of a second
		// Each frame covers the whole picture, with the same pixels transparent.
		g.Disposal = append(g.Disposal, gif.DisposalNone)
	}
	for _, p := range g.Image {
		p.Palette = palette
	}
	// One palette for every frame, so the file holds it once.
	size := frames[0].Bounds().Size()
	g.Config = image.Config{ColorModel: palette, Width: size.X, Height: size.Y}
	return g, nil
}

// enlarge scales img up by a whole number, each pixel becoming a k×k block.
func enlarge(img *image.NRGBA, k int) *image.NRGBA {
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx()*k, b.Dy()*k))
	for y := 0; y < out.Bounds().Dy(); y++ {
		for x := 0; x < out.Bounds().Dx(); x++ {
			out.SetNRGBA(x, y, img.NRGBAAt(b.Min.X+x/k, b.Min.Y+y/k))
		}
	}
	return out
}

func writeFile(path string, data []byte) error {
	if err := saveFile(path, data); err != nil {
		return err
	}
	fmt.Println("wrote", path)
	return nil
}

// saveFile writes a file, making its folder if it has none.
func saveFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// ico builds an .ico file whose images are PNGs (supported since Windows
// Vista): a 6-byte header, a 16-byte entry per image, then the images.
func ico(sizes []int, images [][]byte) []byte {
	var b bytes.Buffer
	le := binary.LittleEndian
	binary.Write(&b, le, [3]uint16{0, 1, uint16(len(images))}) // reserved, type 1 = icon, count

	offset := 6 + 16*len(images)
	for i, data := range images {
		dim := uint8(sizes[i])                 // 256 is written as 0
		b.Write([]byte{dim, dim, 0, 0})        // width, height, palette size, reserved
		binary.Write(&b, le, [2]uint16{1, 32}) // color planes, bits per pixel
		binary.Write(&b, le, [2]uint32{uint32(len(data)), uint32(offset)})
		offset += len(data)
	}
	for _, data := range images {
		b.Write(data)
	}
	return b.Bytes()
}
