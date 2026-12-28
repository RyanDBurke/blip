package main

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/RyanDBurke/blip/internal/art"
)

// iconArt reads the two pieces of art the program icon is made from.
func iconArt(t *testing.T) (full, small *image.NRGBA) {
	t.Helper()
	full, err := readArt(filepath.Join("..", "..", outlined))
	if err != nil {
		t.Fatal(err)
	}
	small, err = readArt(filepath.Join("..", "..", outlinedSmall))
	if err != nil {
		t.Fatal(err)
	}
	return full, small
}

// At every size, the outline goes all the way around Blip and is pure white:
// not cut off at the icon's edge, and not blurred.
func TestIconOutline(t *testing.T) {
	full, small := iconArt(t)
	for _, size := range sizes {
		img := iconPicture(full, small, size)
		clear := func(x, y int) bool { // outside the icon counts as clear
			return !image.Pt(x, y).In(img.Bounds()) || img.NRGBAAt(x, y).A == 0
		}
		bad := 0
		for y := range size {
			for x := range size {
				if clear(x, y) {
					continue
				}
				c := img.NRGBAAt(x, y)
				edge := clear(x-1, y) || clear(x+1, y) || clear(x, y-1) || clear(x, y+1)
				if c.A != 255 || edge && c != white {
					bad++
				}
			}
		}
		if bad > 0 {
			t.Errorf("%d px: %d pixels blurred, or on Blip's edge and not white", size, bad)
		}
	}
}

// Blip fills as much of each size as whole-pixel enlarging allows, so a change
// to the art can't quietly shrink him.
func TestIconFill(t *testing.T) {
	want := map[int]int{
		16: 16, 20: 18, 24: 18, 28: 18, 32: 32, 40: 36, 48: 48, 64: 64, 96: 90, 128: 126, 256: 252,
	}
	full, small := iconArt(t)
	for _, size := range sizes {
		img := iconPicture(full, small, size)
		if got := img.Bounds().Size(); got != image.Pt(size, size) {
			t.Errorf("%d px: picture is %v", size, got)
		}
		if got := trim(img).Bounds().Size(); got != image.Pt(want[size], want[size]) {
			t.Errorf("%d px: Blip is %v, want %d px square", size, got, want[size])
		}
	}
}

// The committed .syso files hold the icon this tool draws, at every size. If
// this fails, rerun the commands at the top of main.go and commit the .syso
// files. It compares pixels, as another version of Go may compress the pictures
// differently.
func TestCommittedIcons(t *testing.T) {
	full, small := iconArt(t)
	for _, program := range []string{"blip", "blip-tray"} {
		for _, arch := range []string{"amd64", "arm64"} {
			name := filepath.Join("cmd", program, "rsrc_windows_"+arch+".syso")
			b, err := os.ReadFile(filepath.Join("..", "..", name))
			if err != nil {
				t.Error(err)
				continue
			}
			got := pngsIn(t, b)
			if len(got) != len(sizes) {
				t.Errorf("%s has %d pictures, want %d", name, len(got), len(sizes))
			}
			for _, size := range sizes {
				img := got[size]
				if img == nil {
					t.Errorf("%s has no %d px picture", name, size)
				} else if string(img.Pix) != string(iconPicture(full, small, size).Pix) {
					t.Errorf("%s: the %d px picture isn't what the tool draws", name, size)
				}
			}
		}
	}
}

// pngsIn returns the PNGs inside a file, by width. A .syso file holds each of
// the icon's pictures as a whole PNG.
func pngsIn(t *testing.T, b []byte) map[int]*image.NRGBA {
	t.Helper()
	found := map[int]*image.NRGBA{}
	start := []byte("\x89PNG\r\n\x1a\n")
	for {
		i := bytes.Index(b, start)
		if i < 0 {
			return found
		}
		img, err := art.Decode(b[i:]) // stops at the PNG's end
		if err != nil {
			t.Fatal(err)
		}
		found[img.Bounds().Dx()] = img
		b = b[i+len(start):]
	}
}
