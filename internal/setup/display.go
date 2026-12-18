package setup

import "golang.org/x/sys/windows/registry"

// showBlipValue, in HKCU\Software\Blip, is 1 when the tray shows Blip with
// the state dot in his corner instead of just the dot (TODO_0071). Missing
// means just the dot, the default. It replaces v0.4.0's DotOnly value
// (TODO_0065), which is no longer read.
const showBlipValue = "ShowBlip"

// ShowBlip reports whether the tray is set to show Blip with the dot.
func ShowBlip() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, blipKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(showBlipValue)
	return err == nil && v == 1
}

// SetShowBlip remembers whether the tray shows Blip with the dot. Turning it
// off removes the value, so the default needs nothing stored.
func SetShowBlip(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, blipKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if on {
		return k.SetDWordValue(showBlipValue, 1)
	}
	if err := k.DeleteValue(showBlipValue); err != nil && err != registry.ErrNotExist {
		return err
	}
	return nil
}
