// Issue #53: this package does several unrelated jobs; split it up

package setup

import (
	"errors"
	"image/color"

	"golang.org/x/sys/windows/registry"
)

// Values in HKCU\Software\Blip for how the tray looks. Each is 1 when the
// user has changed it from the default, and missing otherwise, so the
// defaults need nothing stored.
const (
	// singleIconValue is 1 when the tray shows one icon for every session
	// instead of one per session.
	singleIconValue = "SingleIcon"
)

// zoomValue is the zoom in percent, or missing at 100%.
const zoomValue = "Zoom"

// Zooms are the sizes the user can pick for the session list and the menu, in
// percent, on top of Windows' own scaling.
var Zooms = []int{100, 125, 150, 175, 200}

// Zoom is the one the user picked.
func Zoom() int {
	k, err := registry.OpenKey(registry.CURRENT_USER, blipKey, registry.QUERY_VALUE)
	if err != nil {
		return 100
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(zoomValue)
	if err != nil {
		return 100
	}
	return realZoom(v)
}

// realZoom is v if it's one of Zooms, or else 100: the registry could say
// anything.
func realZoom(v uint64) int {
	for _, z := range Zooms {
		if uint64(z) == v {
			return z
		}
	}
	return 100
}

// SetZoom remembers one of Zooms.
func SetZoom(percent int) error {
	if percent == 100 {
		return setFlag(zoomValue, false)
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, blipKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetDWordValue(zoomValue, uint32(percent))
}

// IconPerSession reports whether the tray shows an icon for each session
// (the default) rather than one for all of them.
func IconPerSession() bool {
	return !flag(singleIconValue)
}

// SetIconPerSession remembers whether the tray shows an icon for each session.
func SetIconPerSession(on bool) error {
	return setFlag(singleIconValue, !on)
}

// Color is a dot color whose blinking the user can turn on or off in the
// tray menu.
type Color int

// The colors, in the order the menu lists them: most urgent first.
const (
	Red    Color = iota // needs you: blinks unless turned off
	Yellow              // working: blinks unless turned off
	Green               // done or stopped: steady unless turned on
)

// Colors lists every color whose blinking can be set.
var Colors = []Color{Red, Yellow, Green}

// blinkSettings gives each color's default and the value under
// HKCU\Software\Blip that is 1 when the user has changed it: BlinkGreen,
// SteadyYellow, SteadyRed.
var blinkSettings = [...]struct {
	value     string
	byDefault bool // blinks when the value is missing
}{
	Green:  {"BlinkGreen", false},
	Yellow: {"SteadyYellow", true},
	Red:    {"SteadyRed", true},
}

// Blinks reports whether the tray's c dots blink.
func Blinks(c Color) bool {
	return blinks(c, flag(blinkSettings[c].value))
}

// blinks reports whether c dots blink when the user has (changed) or hasn't
// changed the default.
func blinks(c Color, changed bool) bool {
	return changed != blinkSettings[c].byDefault
}

// SetBlinks remembers whether the tray's c dots blink.
func SetBlinks(c Color, on bool) error {
	s := blinkSettings[c]
	return setFlag(s.value, on != s.byDefault)
}

// LightTaskbar reports whether the user's taskbar is light: Windows' own light
// or dark setting, which is separate from the one for apps. If it can't be
// read, the taskbar is taken to be dark, as Blip always assumed.
func LightTaskbar() bool {
	return themeSetting("SystemUsesLightTheme", false)
}

// LightApps reports whether the user's apps are light, which the session list
// and the menu follow. If it can't be read they're light, as Windows assumes.
func LightApps() bool {
	return themeSetting("AppsUseLightTheme", true)
}

// Accent is the user's Windows accent color, in the shade that Windows' own
// switches have in light or dark apps. If it can't be read, it's the one Windows
// comes with.
func Accent(light bool) color.NRGBA {
	var palette []byte
	k, err := registry.OpenKey(registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Explorer\Accent`, registry.QUERY_VALUE)
	if err == nil {
		defer k.Close()
		palette, _, _ = k.GetBinaryValue("AccentPalette")
	}
	return accentFrom(palette, light)
}

// accentFrom takes the shade from AccentPalette: 8 colors of 4 bytes (red,
// green, blue and one that isn't used), from the lightest to the darkest, with
// the accent color itself fourth. The last one is something else.
func accentFrom(palette []byte, light bool) color.NRGBA {
	shade := 1 // two lighter
	if light {
		shade = 4 // one darker
	}
	if len(palette) != 32 {
		if light {
			return color.NRGBA{0x00, 0x67, 0xC0, 0xFF}
		}
		return color.NRGBA{0x4C, 0xC2, 0xFF, 0xFF}
	}
	c := palette[shade*4:]
	return color.NRGBA{c[0], c[1], c[2], 0xFF}
}

// themeSetting reads one of Windows' light or dark settings, or returns
// missing if it isn't there.
func themeSetting(name string, missing bool) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return missing
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(name)
	if err != nil {
		return missing
	}
	return v == 1
}

// flag reports whether a value under HKCU\Software\Blip is 1.
func flag(name string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, blipKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(name)
	return err == nil && v == 1
}

// setFlag sets a value under HKCU\Software\Blip to 1, or removes it.
func setFlag(name string, on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, blipKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if on {
		return k.SetDWordValue(name, 1)
	}
	if err := k.DeleteValue(name); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
