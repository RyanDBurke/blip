package win

import (
	"fmt"
	"sync"
	"syscall"

	"golang.org/x/sys/windows"
)

// Windows draws classic menus light unless the program opts in to dark mode,
// and has no documented way to opt in (TODO_0079). These uxtheme.dll functions
// are what other programs use. They have no names, only numbers (ordinals),
// and could change, so a missing one just leaves the menus light.
const (
	ordRefreshImmersiveColorPolicyState = 104
	ordSetPreferredAppMode              = 135
	ordFlushMenuThemes                  = 136

	// appModeAllowDark makes menus follow the user's light or dark app setting.
	appModeAllowDark = 1

	// minDarkMenuBuild is Windows 10 1903. Before it, ordinal 135 was a
	// different function.
	minDarkMenuBuild = 18362
)

// menuTheme looks the functions up once, failing if any is missing.
var menuTheme = sync.OnceValues(func() (procs struct{ refresh, setMode, flush uintptr }, err error) {
	if b := windows.RtlGetVersion().BuildNumber; b < minDarkMenuBuild {
		return procs, fmt.Errorf("no dark menus before Windows build %d (this is %d)", minDarkMenuBuild, b)
	}
	if err := uxtheme.Load(); err != nil {
		return procs, err
	}
	for _, f := range []struct {
		ordinal uintptr
		addr    *uintptr
	}{
		{ordRefreshImmersiveColorPolicyState, &procs.refresh},
		{ordSetPreferredAppMode, &procs.setMode},
		{ordFlushMenuThemes, &procs.flush},
	} {
		if *f.addr, err = windows.GetProcAddressByOrdinal(windows.Handle(uxtheme.Handle()), f.ordinal); err != nil {
			return procs, fmt.Errorf("uxtheme ordinal %d: %w", f.ordinal, err)
		}
	}
	return procs, nil
})

// FollowMenuTheme makes this program's menus dark when the user's apps are
// dark, and light when they're light. Call it before showing a menu, so a
// change of setting is picked up. If it fails, menus stay as they were.
func FollowMenuTheme() error {
	procs, err := menuTheme()
	if err != nil {
		return err
	}
	syscall.SyscallN(procs.setMode, appModeAllowDark)
	syscall.SyscallN(procs.refresh)
	syscall.SyscallN(procs.flush)
	return nil
}
