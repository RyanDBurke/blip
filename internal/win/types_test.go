package win

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The struct sizes must match the Windows headers exactly, or Windows reads
// the wrong bytes. These are the 64-bit sizes (x64 and ARM64).
func TestStructSizes(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("sizes below are for 64-bit Windows")
	}
	tests := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"NOTIFYICONDATAW", unsafe.Sizeof(NOTIFYICONDATAW{}), 976},
		{"WNDCLASSEXW", unsafe.Sizeof(WNDCLASSEXW{}), 80},
		{"MSG", unsafe.Sizeof(MSG{}), 48},
		{"BITMAPINFOHEADER", unsafe.Sizeof(BITMAPINFOHEADER{}), 40},
		{"ICONINFO", unsafe.Sizeof(ICONINFO{}), 32},
		{"MENUITEMINFOW", unsafe.Sizeof(MENUITEMINFOW{}), 80},
		{"NONCLIENTMETRICSW", unsafe.Sizeof(NONCLIENTMETRICSW{}), 504},
		{"NOTIFYICONIDENTIFIER", unsafe.Sizeof(NOTIFYICONIDENTIFIER{}), 40},
		{"MONITORINFO", unsafe.Sizeof(MONITORINFO{}), 40},
		{"PAINTSTRUCT", unsafe.Sizeof(PAINTSTRUCT{}), 72},
		{"VARIANT", unsafe.Sizeof(variant{}), 24},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("sizeof(%s) = %d, want %d", tt.name, tt.got, tt.want)
		}
	}
}

func TestSetTip(t *testing.T) {
	var n NOTIFYICONDATAW
	n.SetTip("Blip")
	if n.SzTip[0] != 'B' || n.SzTip[4] != 0 {
		t.Errorf("short tip not copied: %v", n.SzTip[:6])
	}

	long := make([]byte, 300)
	for i := range long {
		long[i] = 'x'
	}
	n.SetTip(string(long))
	if n.SzTip[126] != 'x' || n.SzTip[127] != 0 {
		t.Errorf("long tip should keep 127 characters and end in zero")
	}

	n.SetTip("a\x00b") // a zero would end the text early
	if got := windows.UTF16ToString(n.SzTip[:]); got != "a b" {
		t.Errorf("tip with a zero character = %q, want %q", got, "a b")
	}
}
