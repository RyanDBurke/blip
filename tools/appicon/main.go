// Command appicon makes the program icon Explorer and Task Manager show for
// blip.exe and blip-tray.exe (TODO_0044), and the README's pictures of Blip.
// It's a developer tool, not shipped.
//
// The icon is Blip's art with no state dot, at every size Windows asks for,
// scaled with the same rules as the tray icon (art.Fit), so pixel art stays
// sharp instead of blurring.
//
// The README's pictures (docs/readme-images/). Blip is enlarged by whole pixels
// because GitHub would blur 24 px art; all of those use
// assets/icons/24/blip-outline.png (Blip with a 1 px white outline): at the
// top, an animated GIF with a blinking green dot (blip-*.gif); in the dot
// table, a PNG with each state dot (state-*.png). The dot table's Dot column
// shows each state's big dot (dot-*.png), drawn at full size. Each picture is
// made twice: *-dark with light outlines, for GitHub's dark mode, and *-light
// with black ones, for its light mode (TODO_0088).
//
// Rerun these steps whenever the art or the dot colors change, and commit
// docs/readme-images/ and the .syso files (from the repo root):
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
var readmeDir = filepath.Join("docs", "readme-images")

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
	name   string    // the file is <name>-light.png and <name>-dark.png
	source string    // art drawn just for this picture, used as drawn; "" for the tray icon
	dot    bool      // paint a state dot
	state  art.State // which dot
	scale  int       // 24 px × scale; the README shows it at half that
}{
	// The dot table: outlined Blip with each dot. Shown at 48 px.
	{"state-needs", outlined, true, art.Needs, 4},
	{"state-working", outlined, true, art.Working, 4},
	{"state-done", outlined, true, art.Done, 4},
	{"state-sleeping", outlined, true, art.Sleeping, 4},
}

// AUDIT_0036: this comment is out of date (see docs/audit.md)

// The dot table's Dot column: each state's big dot (the tray's "Show only the
// dot" style, TODO_0065), drawn at 48 px and shown at 24 px. It's drawn at
// full size, smooth edges and all, rather than enlarged.
var readmeDots = []struct {
	name  string
	state art.State
}{
	{"dot-needs", art.Needs},
	{"dot-working", art.Working},
	{"dot-done", art.Done},
	{"dot-sleeping", art.Sleeping},
}

const readmeDotSize = 48

// The top of the README (TODO_0072): outlined Blip with done's green dot,
// blinking between its bright and dim frames, looping forever. Like the PNGs
// it's saved at twice the size the README shows it (192 px).
const (
	readmeGIF      = "blip" // blip-light.gif and blip-dark.gif
	readmeGIFScale = 16     // 24 px × 16
	// readmeFrameMs blinks 10% less often than the tray's 500 ms frames
	// (user, 2026-12-18): 555.6 ms, rounded to GIF's hundredths of a second.
	readmeFrameMs = 560
)

// outlined is Blip with a 1 px white outline, drawn for the README.
var outlined = filepath.Join("assets", "icons", "24", "blip-outline.png")

// A theme is one of GitHub's two color modes. The README's <picture> tags show
// the pictures whose outlines stand out against it (TODO_0088).
type theme struct {
	suffix string
	light  bool
}

var themes = []theme{{"-light", true}, {"-dark", false}}

func readmeImages(img *image.NRGBA) error {
	for _, t := range themes {
		if err := themeImages(img, t); err != nil {
			return err
		}
	}
	return nil
}

// themeImages writes every README picture for one theme.
func themeImages(img *image.NRGBA, t theme) error {
	ring := art.RingFor(t.light)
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
			if t.light {
				darkenOutline(icon)
			}
		}
		if ri.dot {
			fill := art.Frames(ri.state)[0] // the bright frame of a blinking dot
			art.PaintDot(icon, fill, ring)
		}
		if err := writePNG(filepath.Join(readmeDir, ri.name+t.suffix+".png"), enlarge(icon, ri.scale)); err != nil {
			return err
		}
	}
	for _, d := range readmeDots {
		fill := art.Frames(d.state)[0] // the bright frame of a blinking dot
		dot := art.RenderBigDot(readmeDotSize, fill, ring)
		if err := writePNG(filepath.Join(readmeDir, d.name+t.suffix+".png"), dot); err != nil {
			return err
		}
	}
	return readmeAnimation(t)
}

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
				img.SetNRGBA(q.X, q.Y, art.DarkRing)
				next = append(next, q)
			}
		}
	}
}

// readmeAnimation writes the README's top picture for one theme: a bright
// frame, then a dim one.
func readmeAnimation(t theme) error {
	src, err := os.ReadFile(outlined)
	if err != nil {
		return err
	}
	var frames []*image.NRGBA
	for _, fill := range art.Frames(art.Done) { // bright, then dim (TODO_0075)
		icon, err := art.Decode(src) // a fresh copy: PaintDot draws in place
		if err != nil {
			return fmt.Errorf("%s: %w", outlined, err)
		}
		if t.light {
			darkenOutline(icon)
		}
		art.PaintDot(icon, fill, art.RingFor(t.light))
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
	return writeFile(filepath.Join(readmeDir, readmeGIF+t.suffix+".gif"), b.Bytes())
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
