// Command appicon makes the program icon Explorer and Task Manager show for
// blip.exe and blip-tray.exe (TODO044). It's a developer tool, not shipped.
//
// The icon is Blip's art with no state dot, at every size Windows asks for,
// scaled with the same rules as the tray icon (art.Fit), so pixel art stays
// sharp instead of blurring.
//
// Rerun both steps whenever assets/icons/24/blip.png changes, and commit the
// .syso files (from the repo root):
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
	"flag"
	"fmt"
	"image/png"
	"os"
	"path/filepath"

	"github.com/RyanDBurke/blip/assets"
	"github.com/RyanDBurke/blip/internal/art"
)

// sizes are the icon sizes Explorer, the taskbar and Task Manager use from
// 100% to 300% scaling.
var sizes = []int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256}

func main() {
	out := flag.String("o", filepath.Join("dist", "blip.ico"), "output .ico file")
	flag.Parse()
	if err := run(*out); err != nil {
		fmt.Fprintln(os.Stderr, "appicon:", err)
		os.Exit(1)
	}
	fmt.Println("wrote", *out)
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

	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	return os.WriteFile(out, ico(sizes, images), 0o644)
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
