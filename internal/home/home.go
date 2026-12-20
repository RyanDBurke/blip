// Package home finds Blip's home: the folder that holds its programs, status
// files, custom icons and log. (Not the user's home folder.)
package home

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// Dir is Blip's home, %LOCALAPPDATA%\Blip. If LOCALAPPDATA is missing or isn't
// a full path, it asks Windows where the folder is. It never returns a
// relative path, which would put Blip's files in the user's project.
func Dir() (string, error) {
	return dir(os.Getenv("LOCALAPPDATA"), askWindows)
}

// askWindows asks Windows for the AppData\Local folder of the user running
// Blip. Without the user's token, Windows works it out from USERPROFILE, which
// may be wrong too.
func askWindows() (string, error) {
	var user windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(),
		windows.TOKEN_QUERY|windows.TOKEN_IMPERSONATE|windows.TOKEN_DUPLICATE, &user); err != nil {
		return "", err
	}
	defer user.Close()
	return user.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
}

// dir is Dir, given LOCALAPPDATA's value and how to ask Windows. It only asks
// when it has to: that takes about 5 ms, and `blip hook` has to be fast.
func dir(env string, ask func() (string, error)) (string, error) {
	if filepath.IsAbs(env) {
		return filepath.Join(env, "Blip"), nil
	}
	local, err := ask()
	if err == nil && !filepath.IsAbs(local) {
		err = fmt.Errorf("it answered %q, which isn't a full path", local)
	}
	if err != nil {
		problem := "isn't set"
		if env != "" {
			problem = fmt.Sprintf("is %q, which isn't a full path", env)
		}
		return "", fmt.Errorf("can't find your AppData\\Local folder, where Blip is installed.\n"+
			"The LOCALAPPDATA environment variable %s, and Windows couldn't say where the folder is:\n  %w", problem, err)
	}
	return filepath.Join(local, "Blip"), nil
}
