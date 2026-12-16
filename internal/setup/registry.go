// Package setup changes Windows and Claude Code settings for Blip: pinning
// the tray icon, starting with Windows, and (later) Claude Code's hooks.
package setup

import (
	"errors"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	// runKey lists programs Windows starts when the user signs in.
	runKey   = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue = "Blip"

	// iconsKey has one subkey per tray icon Windows has seen. Its IsPromoted
	// value is the "show on taskbar" switch in Settings.
	iconsKey = `Control Panel\NotifyIconSettings`

	// blipKey is where Blip remembers its own settings.
	blipKey = `Software\Blip`
	// pinnedValue records that Blip pinned itself once, so if the user
	// later moves it back into the ^ overflow, it stays there.
	pinnedValue = "PinnedOnce"
)

// StartsWithWindows reports whether exe is set to start when the user signs in.
func StartsWithWindows(exe string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(runValue)
	return err == nil && samePath(strings.Trim(v, `"`), exe)
}

// SetStartWithWindows turns starting exe at sign-in on or off.
func SetStartWithWindows(exe string, on bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if on {
		return k.SetStringValue(runValue, `"`+exe+`"`)
	}
	if err := k.DeleteValue(runValue); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

// PinOnce moves exe's tray icon out of the ^ overflow onto the taskbar, the
// first time only. It reports whether that's settled: true if it pinned the
// icon now or did so before; false if Windows hasn't recorded the icon yet
// (it does shortly after the icon first appears), so try again later.
func PinOnce(exe string) bool {
	blip, _, err := registry.CreateKey(registry.CURRENT_USER, blipKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return true // can't remember it, so don't keep trying
	}
	defer blip.Close()
	if done, _, err := blip.GetIntegerValue(pinnedValue); err == nil && done == 1 {
		return true
	}

	icons, err := registry.OpenKey(registry.CURRENT_USER, iconsKey, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return false
	}
	defer icons.Close()
	names, err := icons.ReadSubKeyNames(-1)
	if err != nil {
		return false
	}
	pinned := false
	for _, name := range names {
		k, err := registry.OpenKey(icons, name, registry.QUERY_VALUE|registry.SET_VALUE)
		if err != nil {
			continue
		}
		path, _, err := k.GetStringValue("ExecutablePath")
		if err == nil && samePath(expandKnownFolder(path), exe) {
			if k.SetDWordValue("IsPromoted", 1) == nil {
				pinned = true
			}
		}
		k.Close()
	}
	if pinned {
		blip.SetDWordValue(pinnedValue, 1)
	}
	return pinned
}

// expandKnownFolder turns a path that starts with a known-folder ID, like
// "{F1B32785-6FBA-4FCF-9D55-7B8E7F157091}\Blip\blip-tray.exe", into a real
// path. Windows stores some tray icons' paths that way.
func expandKnownFolder(path string) string {
	if !strings.HasPrefix(path, "{") {
		return path
	}
	end := strings.Index(path, "}")
	if end < 0 {
		return path
	}
	id, err := windows.GUIDFromString(path[:end+1])
	if err != nil {
		return path
	}
	dir, err := windows.KnownFolderPath((*windows.KNOWNFOLDERID)(&id), 0)
	if err != nil {
		return path
	}
	return dir + path[end+1:]
}

// samePath compares two file paths the way Windows does: ignoring case.
func samePath(a, b string) bool {
	return a != "" && strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}
