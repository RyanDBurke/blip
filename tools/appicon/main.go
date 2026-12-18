// Command appicon makes the program icon Explorer and Task Manager show for
// blip.exe and blip-tray.exe (TODO_0044), and the README's pictures of Blip.
// It's a developer tool, not shipped.
//
// The icon is Blip's art with no state dot, at every size Windows asks for,
// scaled with the same rules as the tray icon (art.Fit), so pixel art stays
// sharp instead of blurring.
//
// The README's pictures (docs/images/). Blip is enlarged by whole pixels
// because GitHub would blur 24 px art; all of those use
// assets/icons/24/blip-outline.png (Blip with a 1 px white outline): at the
// top, an animated GIF with a blinking green dot (blip.gif); in the dot
// table, a PNG with each state dot. The dot table's Dot column shows each
// state's big dot (dot-*.png), drawn at full size.
//
// Rerun these steps whenever the art or the dot colors change, and commit
// docs/images/ and the .syso files (from the repo root):
//
//	go run ./tools/appicon
//	go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64,arm64 --manifest none --icon dist/blip.ico --out cmd/blip/rsrc
//	go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64,arm64 --manifest none --icon dist/blip.ico --out cmd/blip-tray/rsrc
//
// The first writes dist/blip.ico (gitignored). go-winres turns it into
// rsrc_windows_<arch>.syso files, which `go build` links in by itself. It's
// run by version, not listed in go.mod: it's never part of Blip's programs.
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

	"github.com/RyanDBurke/blip/assets"
	"github.com/RyanDBurke/blip/internal/art"
)

// sizes are the icon sizes Explorer, the taskbar and Task Manager use from
// 100% to 300% scaling.
var sizes = []int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256}

// readmeDir holds the README's pictures of Blip, committed with the repo.
var readmeDir = filepath.Join("docs", "images")

func main() {
	out := flag.String("o", filepath.Join("dist", "blip.ico"), "output .ico file")
	flag.Parse()
	if err := run(*out); err != nil {
		fmt.Fprintln(os.Stderr, "appicon:", err)
		os.Exit(1)
	}
}

func run(out string) error {
	img, err := art.Decode(assets.Blip24)
	if err != nil {
		return err
	}
	img = art.Trim(img)

	// One PNG per size.
	var images [][]byte
	for _, size := range sizes {
		var b bytes.Buffer
		if err := png.Encode(&b, art.Fit(img, size)); err != nil {
			return fmt.Errorf("encode %d px: %w", size, err)
		}
		images = append(images, b.Bytes())
	}

	if err := writeFile(out, ico(sizes, images)); err != nil {
		return err
	}
	return readmeImages(img)
}

// The README's pictures, enlarged by whole pixels so nothing blurs. Each is
// saved at twice the size the README shows it, so it stays sharp on
// high-DPI screens too (and halving it on ordinary screens is exact).
var readmeImageList = []struct {
	name   string
	source string    // art drawn just for this picture, used as drawn; "" for the tray icon
	dot    bool      // paint a state dot
	state  art.State // which dot
	scale  int       // 24 px × scale; the README shows it at half that
}{
	// The dot table: outlined Blip with each dot. Shown at 48 px.
	{"state-needs.png", outlined, true, art.Needs, 4},
	{"state-working.png", outlined, true, art.Working, 4},
	{"state-done.png", outlined, true, art.Done, 4},
	{"state-sleeping.png", outlined, true, art.Sleeping, 4},
}

// The dot table's Dot column: each state's big dot (the tray's "Show only the
// dot" style, TODO_0065), drawn at 48 px and shown at 24 px. It's drawn at
// full size, smooth edges and all, rather than enlarged.
var readmeDots = []struct {
	name  string
	state art.State
}{
	{"dot-needs.png", art.Needs},
	{"dot-working.png", art.Working},
	{"dot-done.png", art.Done},
	{"dot-sleeping.png", art.Sleeping},
}

const readmeDotSize = 48

// The top of the README (TODO_0072): outlined Blip with done's green dot,
// blinking between it and readmeDim, looping forever. Like the PNGs it's saved
// at twice the size the README shows it (192 px).
const (
	readmeGIF      = "blip.gif"
	readmeGIFScale = 16 // 24 px × 16
	// readmeFrameMs blinks 10% less often than the tray's 500 ms frames
	// (user, 2026-12-18): 555.6 ms, rounded to GIF's hundredths of a second.
	readmeFrameMs = 560
)

// readmeDim is the blink's low point. In the tray green doesn't blink, so it
// has no dim color of its own; this is done's green at about half brightness,
// like the tray's dim yellow and red.
var readmeDim = color.NRGBA{0x21, 0x60, 0x2D, 0xFF}

// outlined is Blip with a 1 px white outline, drawn for the README.
var outlined = filepath.Join("assets", "icons", "24", "blip-outline.png")

func readmeImages(img *image.NRGBA) error {
	for _, ri := range readmeImageList {
		icon := art.Fit(img, 24)
		if ri.source != "" {
			b, err := os.ReadFile(ri.source)
			if err != nil {
				return err
			}
			if icon, err = art.Decode(b); err != nil {
				return fmt.Errorf("%s: %w", ri.source, err)
			}
		}
		if ri.dot {
			fill := art.Frames(ri.state)[0] // the bright frame of a blinking dot
			art.PaintDot(icon, fill, art.DefaultRing)
		}
		if err := writePNG(filepath.Join(readmeDir, ri.name), enlarge(icon, ri.scale)); err != nil {
			return err
		}
	}
	for _, d := range readmeDots {
		fill := art.Frames(d.state)[0] // the bright frame of a blinking dot
		dot := art.RenderBigDot(readmeDotSize, fill, art.DefaultRing)
		if err := writePNG(filepath.Join(readmeDir, d.name), dot); err != nil {
			return err
		}
	}
	return readmeAnimation()
}

// readmeAnimation writes the README's top picture: a bright frame, then a dim
// one.
func readmeAnimation() error {
	src, err := os.ReadFile(outlined)
	if err != nil {
		return err
	}
	var frames []*image.NRGBA
	for _, fill := range []color.NRGBA{art.Frames(art.Done)[0], readmeDim} {
		icon, err := art.Decode(src) // a fresh copy: PaintDot draws in place
		if err != nil {
			return fmt.Errorf("%s: %w", outlined, err)
		}
		art.PaintDot(icon, fill, art.DefaultRing)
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
	return writeFile(filepath.Join(readmeDir, readmeGIF), b.Bytes())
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

func writePNG(path string, img image.Image) error {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return err
	}
	return writeFile(path, b.Bytes())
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
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	fmt.Println("wrote", path)
	return nil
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
