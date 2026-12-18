package win

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// NewLazySystemDLL loads DLLs only from the Windows System32 folder, never from
// the current folder, so a planted DLL can't be picked up.
var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")
	oleaut32 = windows.NewLazySystemDLL("oleaut32.dll")
	uxtheme  = windows.NewLazySystemDLL("uxtheme.dll")
)

// callErr turns the error from a failed proc.Call into a Go error that names
// the function. proc.Call always returns a non-nil error value, so callers
// only use this after the return value has signalled failure.
func callErr(name string, err error) error {
	if errno, ok := err.(windows.Errno); ok && errno == 0 {
		return fmt.Errorf("%s failed", name)
	}
	return fmt.Errorf("%s: %w", name, err)
}
