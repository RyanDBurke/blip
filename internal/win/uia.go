package win

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// UI Automation is Windows' accessibility interface: it lets one program
// read and use another's controls. Blip uses it to find and select tabs in
// Windows Terminal (TODO_0052). It's a COM API: each object is a pointer to
// a table of its methods, called by their position in that table. The
// positions below are from the type library in UIAutomationCore.dll.

var (
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
	procSysFreeString    = oleaut32.NewProc("SysFreeString")
)

var (
	clsidCUIAutomation            = windows.GUID{Data1: 0xff48dba4, Data2: 0x60ef, Data3: 0x4201, Data4: [8]byte{0xaa, 0x87, 0x54, 0x10, 0x3e, 0xef, 0x59, 0x4e}}
	iidIUIAutomation              = windows.GUID{Data1: 0x30cbe57d, Data2: 0xd9d0, Data3: 0x452a, Data4: [8]byte{0xab, 0x13, 0x7a, 0xc5, 0xac, 0x48, 0x25, 0xee}}
	iidIUIAutomationSelectionItem = windows.GUID{Data1: 0xa8efa66a, Data2: 0x0fda, Data3: 0x421a, Data4: [8]byte{0x91, 0x94, 0x38, 0x02, 0x1f, 0x35, 0x78, 0xea}}
)

const (
	clsctxInprocServer = 0x1

	treeScopeDescendants = 0x4

	uiaControlTypePropertyID  = 30003
	uiaTabItemControlTypeID   = 50019
	uiaSelectionItemPatternID = 10010

	vtI4 = 3 // VARIANT type: a 32-bit integer
)

// Method positions in each interface's table. 0–2 are IUnknown's.
const (
	methodRelease = 2

	// IUIAutomation
	methodElementFromHandle       = 6
	methodCreatePropertyCondition = 23

	// IUIAutomationElement
	methodFindAll             = 6
	methodGetCurrentPatternAs = 14
	methodGetCurrentName      = 23

	// IUIAutomationElementArray
	methodGetLength  = 3
	methodGetElement = 4

	// IUIAutomationSelectionItemPattern
	methodSelect = 3
)

// object is a COM object: its first word points to its method table.
// Objects are made by Windows, never by Go.
type object struct {
	methods *[64]uintptr
}

// call calls method number m on o, turning a failed HRESULT into an error.
// Pointers in args must be converted to uintptr in the call's own argument
// list, as for proc.Call: the directive below keeps what they point to
// alive and in place until the call returns.
//
//go:uintptrescapes
func (o *object) call(name string, m int, args ...uintptr) error {
	r, _, _ := syscall.SyscallN(o.methods[m], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	if int32(r) < 0 {
		return fmt.Errorf("%s: %w", name, windows.Errno(r))
	}
	return nil
}

// release lets go of o. Safe on nil.
func (o *object) release() {
	if o != nil {
		syscall.SyscallN(o.methods[methodRelease], uintptr(unsafe.Pointer(o)))
	}
}

// variant is a COM VARIANT holding a 32-bit integer: 24 bytes on 64-bit
// Windows. Methods that take one by value get a pointer to it, since x64
// and ARM64 both pass structs this large by reference.
type variant struct {
	vt    uint16
	_     [3]uint16
	value int64 // the I4 is the low 32 bits
	_     int64
}

// UIA is a UI Automation client. Make one with NewUIA on a thread that has
// called windows.CoInitializeEx, use it on that thread, and Release it.
type UIA struct {
	o *object
}

// NewUIA creates a UI Automation client.
func NewUIA() (*UIA, error) {
	var o *object
	r, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidCUIAutomation)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidIUIAutomation)), uintptr(unsafe.Pointer(&o)))
	if int32(r) < 0 {
		return nil, fmt.Errorf("create UI Automation: %w", windows.Errno(r))
	}
	return &UIA{o}, nil
}

// Release frees the client.
func (u *UIA) Release() { u.o.release() }

// Element is a control in another program's window. Release it when done.
type Element struct {
	o *object
}

// Release frees e.
func (e *Element) Release() { e.o.release() }

// Tabs returns the tabs in window hwnd, in the order they're found (left to
// right in Windows Terminal).
func (u *UIA) Tabs(hwnd windows.HWND) ([]*Element, error) {
	var window *object
	if err := u.o.call("ElementFromHandle", methodElementFromHandle, uintptr(hwnd), uintptr(unsafe.Pointer(&window))); err != nil {
		return nil, err
	}
	defer window.release()

	isTab := variant{vt: vtI4, value: uiaTabItemControlTypeID}
	var cond *object
	if err := u.o.call("CreatePropertyCondition", methodCreatePropertyCondition,
		uiaControlTypePropertyID, uintptr(unsafe.Pointer(&isTab)), uintptr(unsafe.Pointer(&cond))); err != nil {
		return nil, err
	}
	defer cond.release()

	var found *object
	if err := window.call("FindAll", methodFindAll, treeScopeDescendants, uintptr(unsafe.Pointer(cond)), uintptr(unsafe.Pointer(&found))); err != nil {
		return nil, err
	}
	if found == nil { // nothing matched
		return nil, nil
	}
	defer found.release()

	var n int32
	if err := found.call("get_Length", methodGetLength, uintptr(unsafe.Pointer(&n))); err != nil {
		return nil, err
	}
	tabs := make([]*Element, 0, n)
	for i := range n {
		var o *object
		if err := found.call("GetElement", methodGetElement, uintptr(i), uintptr(unsafe.Pointer(&o))); err != nil {
			ReleaseAll(tabs)
			return nil, err
		}
		tabs = append(tabs, &Element{o})
	}
	return tabs, nil
}

// ReleaseAll releases every element in es.
func ReleaseAll(es []*Element) {
	for _, e := range es {
		e.Release()
	}
}

// Name returns the element's name: for a Windows Terminal tab, its title.
func (e *Element) Name() (string, error) {
	var bstr *uint16
	if err := e.o.call("get_CurrentName", methodGetCurrentName, uintptr(unsafe.Pointer(&bstr))); err != nil {
		return "", err
	}
	if bstr == nil {
		return "", nil
	}
	defer procSysFreeString.Call(uintptr(unsafe.Pointer(bstr)))
	return windows.UTF16PtrToString(bstr), nil
}

// Select selects the element, as clicking it would: for a tab, switches to it.
func (e *Element) Select() error {
	var pattern *object
	if err := e.o.call("GetCurrentPatternAs", methodGetCurrentPatternAs,
		uiaSelectionItemPatternID, uintptr(unsafe.Pointer(&iidIUIAutomationSelectionItem)), uintptr(unsafe.Pointer(&pattern))); err != nil {
		return err
	}
	if pattern == nil {
		return fmt.Errorf("can't be selected")
	}
	defer pattern.release()
	return pattern.call("Select", methodSelect)
}
