package setup

import (
	"image/color"
	"testing"
)

func TestBlinks(t *testing.T) {
	// Green is steady and yellow and red blink until the user changes
	// them; changing one flips it.
	byDefault := map[Color]bool{Green: false, Yellow: true, Red: true}
	for _, c := range Colors {
		if blinkSettings[c].value == "" {
			t.Errorf("color %d has no registry value", c)
		}
		if got := blinks(c, false); got != byDefault[c] {
			t.Errorf("color %d by default: blinks = %v, want %v", c, got, byDefault[c])
		}
		if got := blinks(c, true); got == byDefault[c] {
			t.Errorf("color %d changed: blinks = %v, want %v", c, got, !byDefault[c])
		}
	}
}

func TestRealZoom(t *testing.T) {
	for v, want := range map[uint64]int{0: 100, 80: 100, 100: 100, 125: 125, 130: 100, 200: 200, 400: 100, 1 << 40: 100} {
		if got := realZoom(v); got != want {
			t.Errorf("%d in the registry is %d%%, want %d%%", v, got, want)
		}
	}
}

func TestAccentFrom(t *testing.T) {
	palette := make([]byte, 32)
	for i := range palette {
		palette[i] = byte(i)
	}
	for _, tt := range []struct {
		name    string
		palette []byte
		light   bool
		want    color.NRGBA
	}{
		{"dark", palette, false, color.NRGBA{4, 5, 6, 255}},
		{"light", palette, true, color.NRGBA{16, 17, 18, 255}},
		{"missing", nil, false, color.NRGBA{0x4C, 0xC2, 0xFF, 255}},
		{"cut short", palette[:20], true, color.NRGBA{0x00, 0x67, 0xC0, 255}},
	} {
		if got := accentFrom(tt.palette, tt.light); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}
