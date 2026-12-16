package win

import "unsafe"

var procShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")

// ShellNotifyIcon adds, changes or removes a tray icon (msg is one of NIM_*).
func ShellNotifyIcon(msg uint32, data *NOTIFYICONDATAW) error {
	data.CbSize = uint32(unsafe.Sizeof(*data))
	r, _, err := procShellNotifyIconW.Call(uintptr(msg), uintptr(unsafe.Pointer(data)))
	if r == 0 {
		return callErr("Shell_NotifyIconW", err)
	}
	return nil
}
