package setup

import (
	"fmt"

	"github.com/RyanDBurke/blip/internal/home"
)

// noFolder is what to do when a folder can't be found: the variable to set and
// an example of its value.
const noFolder = `%w
Nothing was changed.

To fix it, sign out of Windows and back in, then try again. If that doesn't help,
set %s yourself in PowerShell, then run this again from the same window:
  $env:%[2]s = "%s"`

// FindFolders finds what install and uninstall work on: Blip's folder and
// Claude Code's settings.json. Its error says how to fix it.
func FindFolders() (dataDir, settings string, err error) {
	return findFolders(home.Dir, SettingsPath)
}

// findFolders is FindFolders, given how to find each one.
func findFolders(blipDir, settingsPath func() (string, error)) (dataDir, settings string, err error) {
	if dataDir, err = blipDir(); err != nil {
		return "", "", fmt.Errorf(noFolder, err, "LOCALAPPDATA", `C:\Users\<you>\AppData\Local`)
	}
	if settings, err = settingsPath(); err != nil {
		return "", "", fmt.Errorf(noFolder+"\n(Or set CLAUDE_CONFIG_DIR to the folder Claude Code's settings.json is in.)",
			err, "USERPROFILE", `C:\Users\<you>`)
	}
	return dataDir, settings, nil
}
