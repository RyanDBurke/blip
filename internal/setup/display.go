// AUDIT_0040: this package does several unrelated jobs; split it up (see docs/audit.md)

package setup

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

// Values in HKCU\Software\Blip for how the tray looks. Each is 1 when the
// user has changed it from the default, and missing otherwise, so the
// defaults need nothing stored.
const (
	// showBlipValue is 1 when the tray shows Blip with the state dot in his
	// corner instead of just the dot (TODO_0071). It replaces v0.4.0's
	// DotOnly value (TODO_0065), which is no longer read.
	showBlipValue = "ShowBlip"

	// singleIconValue is 1 when the tray shows one icon for every session
	// instead of one per session (TODO_0050).
	singleIconValue = "SingleIcon"
)

// ShowBlip reports whether the tray is set to show Blip with the dot.
func ShowBlip() bool {
	return flag(showBlipValue)
}

// SetShowBlip remembers whether the tray shows Blip with the dot.
func SetShowBlip(on bool) error {
	return setFlag(showBlipValue, on)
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
// tray menu (TODO_0075).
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
// read, the taskbar is taken to be dark, as Blip always assumed (TODO_0080).
func LightTaskbar() bool {
	return themeSetting("SystemUsesLightTheme", false)
}

// LightApps reports whether the user's apps are light, which menus follow. If
// it can't be read they're light, as Windows assumes (TODO_0082).
func LightApps() bool {
	return themeSetting("AppsUseLightTheme", true)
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
