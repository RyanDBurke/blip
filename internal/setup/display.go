package setup

import "golang.org/x/sys/windows/registry"

// dotOnlyValue, in HKCU\Software\Blip, is 1 when the tray shows just the dot
// instead of Blip with the dot (TODO_0065). Missing means Blip with the dot.
const dotOnlyValue = "DotOnly"

// DotOnly reports whether the tray is set to show just the dot.
func DotOnly() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, blipKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(dotOnlyValue)
	return err == nil && v == 1
}

// SetDotOnly remembers whether the tray shows just the dot. Turning it off
// removes the value, so the default needs nothing stored.
func SetDotOnly(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, blipKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if on {
		return k.SetDWordValue(dotOnlyValue, 1)
	}
	if err := k.DeleteValue(dotOnlyValue); err != nil && err != registry.ErrNotExist {
		return err
	}
	return nil
}
