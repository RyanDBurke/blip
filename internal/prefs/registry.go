// Package prefs is the user's preferences in the registry that the tray reads
// and changes: Blip's own settings, starting with Windows and where the tray
// icons sit. It also reads the ones of Windows that the tray follows, such as
// light or dark. What Blip's two programs share about the tray is here too: the
// names they find the running one by, and the environment it's started with.
package prefs

import (
	"errors"
	"fmt"
	"os"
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

	// Key is where Blip remembers its own settings.
	Key = `Software\Blip`
	// pinnedValue records that Blip pinned his first tray icon once, so if
	// the user later moves it back into the ^ overflow, it stays there. The
	// other icons have their own: PinnedOnce2 to PinnedOnce5.
	pinnedValue = "PinnedOnce"
)

// pinnedName is the value in HKCU\Software\Blip recording that tray icon uid
// was pinned.
func pinnedName(uid uint32) string {
	if uid == 1 {
		return pinnedValue
	}
	return fmt.Sprintf("%s%d", pinnedValue, uid)
}

// StartsWithWindows reports whether exe is set to start when the user signs in.
func StartsWithWindows(exe string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(runValue)
	return err == nil && SamePath(strings.Trim(v, `"`), exe)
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

// PinOnce moves one of exe's tray icons (by its ID) out of the ^ overflow onto
// the taskbar, the first time only. Icon 1, which Blip always has, is pinned.
// The others, which show more sessions, copy icon 1's setting
// instead: if the user has moved Blip into the overflow, they go there too.
// It reports whether that's settled: true if it set the icon now or did so
// before; false if Windows hasn't recorded the icon yet (it does shortly
// after the icon first appears), so try again later.
func PinOnce(exe string, uid uint32) bool {
	blip, _, err := registry.CreateKey(registry.CURRENT_USER, Key, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return true // can't remember it, so don't keep trying
	}
	defer blip.Close()
	if done, _, err := blip.GetIntegerValue(pinnedName(uid)); err == nil && done == 1 {
		return true
	}

	icons, err := registry.OpenKey(registry.CURRENT_USER, iconsKey, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return false
	}
	defer icons.Close()
	keys := iconKeys(icons, exe)
	if len(keys[uid]) == 0 {
		return false
	}
	promoted := uint64(1)
	if uid != 1 {
		if v, ok := isPromoted(icons, keys[1]); ok {
			promoted = v
		}
	}
	pinned := false
	for _, name := range keys[uid] {
		k, err := registry.OpenKey(icons, name, registry.SET_VALUE)
		if err != nil {
			continue
		}
		if k.SetDWordValue("IsPromoted", uint32(promoted)) == nil {
			pinned = true
		}
		k.Close()
	}
	if pinned {
		blip.SetDWordValue(pinnedName(uid), 1)
	}
	return pinned
}

// iconKeys finds the subkeys of icons (NotifyIconSettings) that Windows keeps
// for exe's tray icons, by icon ID.
func iconKeys(icons registry.Key, exe string) map[uint32][]string {
	names, err := icons.ReadSubKeyNames(-1)
	if err != nil {
		return nil
	}
	keys := map[uint32][]string{}
	for _, name := range names {
		k, err := registry.OpenKey(icons, name, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		path, _, err := k.GetStringValue("ExecutablePath")
		if err == nil && SamePath(expandKnownFolder(path), exe) {
			if uid, _, err := k.GetIntegerValue("UID"); err == nil {
				keys[uint32(uid)] = append(keys[uint32(uid)], name)
			}
		}
		k.Close()
	}
	return keys
}

// isPromoted reads the "show on taskbar" switch of the first of names (subkeys
// of icons) that has one.
func isPromoted(icons registry.Key, names []string) (uint64, bool) {
	for _, name := range names {
		k, err := registry.OpenKey(icons, name, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		v, _, err := k.GetIntegerValue("IsPromoted")
		k.Close()
		if err == nil {
			return v, true
		}
	}
	return 0, false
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

// SamePath compares two file paths the way Windows does: ignoring case.
func SamePath(a, b string) bool {
	return a != "" && strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// HasStartEntry reports whether any Blip is set to start with Windows.
func HasStartEntry() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(runValue)
	return err == nil
}

// DeleteStartEntry stops Blip starting with Windows.
func DeleteStartEntry() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.DeleteValue(runValue)
}

// HasSaved reports whether Blip has saved any settings of its own.
func HasSaved() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, Key, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	k.Close()
	return true
}

// DeleteSaved removes all of Blip's own settings.
func DeleteSaved() error {
	return registry.DeleteKey(registry.CURRENT_USER, Key)
}

// TrayMutex is the tray's single-instance lock, a named lock in this Windows
// session: whichever blip-tray creates it first is the one that runs. While
// uninstall holds it, no tray can start, and hooks don't try to start one.
const TrayMutex = `Local\Blip.Tray`

// TrayClass is the class of the tray's hidden window. `blip-tray --quit`,
// install and uninstall find the running tray by it.
const TrayClass = "BlipTrayWindow"

// TrayEnv is the environment to start the tray with: only what it needs, and
// not that of the program starting it, which may hold API keys.
//
// It's never empty: Go would then pass on the whole environment.
func TrayEnv() []string {
	env := []string{"SystemRoot=" + os.Getenv("SystemRoot")} // in the paths of many of Windows' own components
	if local := os.Getenv("LOCALAPPDATA"); local != "" {     // where Blip's folder is; without it, the tray asks Windows
		env = append(env, "LOCALAPPDATA="+local)
	}
	return env
}
