package win

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// What the session list and the menu need besides popup.go: a standard list box
// that its parent draws. Screen readers know the control, so they read its rows, and it
// handles the arrow keys.

var (
	procSendMessageW      = user32.NewProc("SendMessageW")
	procSetWindowTextW    = user32.NewProc("SetWindowTextW")
	procSetWindowLongPtrW = user32.NewProc("SetWindowLongPtrW")
	procCallWindowProcW   = user32.NewProc("CallWindowProcW")
	procSetFocus          = user32.NewProc("SetFocus")
	procMoveWindow        = user32.NewProc("MoveWindow")
	procTrackMouseEvent   = user32.NewProc("TrackMouseEvent")
)

const (
	wsChild             = 0x40000000
	wsVisible           = 0x10000000
	lbsOwnerDrawVar     = 0x0020 // LBS_OWNERDRAWVARIABLE: each row has its own height
	lbsHasStrings       = 0x0040 // it keeps the rows' text, which screen readers get
	lbsNoIntegralHeight = 0x0100

	wmSetRedraw       = 0x000B
	lbAddString       = 0x0180
	lbInsertString    = 0x0181
	lbDeleteString    = 0x0182
	lbResetContent    = 0x0184
	lbSetCurSel       = 0x0186
	lbGetCurSel       = 0x0188
	lbSetItemHeight   = 0x01A0
	odsSelected       = 0x0001
	tmeLeave          = 0x0002
	gwlpWndProc       = ^uintptr(3) // -4
	noRow             = ^uintptr(0) // -1
	listBoxClass      = "LISTBOX"
	listBoxFirstError = -2 // LB_ERRSPACE; LB_ERR is -1
)

// DRAWITEMSTRUCT is what WM_DRAWITEM asks to have drawn.
type DRAWITEMSTRUCT struct {
	CtlType, CtlID, ItemID, ItemAction, ItemState uint32
	HwndItem                                      windows.HWND
	Hdc                                           windows.Handle
	Item                                          windows.Rect
	ItemData                                      uintptr
}

// TRACKMOUSEEVENT asks for a message when the mouse leaves a window.
type TRACKMOUSEEVENT struct {
	CbSize, Flags uint32
	HwndTrack     windows.HWND
	HoverTime     uint32
}

// ListBox is a list box whose parent draws its rows (WM_DRAWITEM).
type ListBox windows.HWND

// CreateListBox makes an empty list box in parent. Until Move, it has no size.
func CreateListBox(parent windows.HWND, instance windows.Handle) (ListBox, error) {
	hwnd, err := CreateWindowEx(0, windows.StringToUTF16Ptr(listBoxClass), nil,
		wsChild|wsVisible|lbsOwnerDrawVar|lbsHasStrings|lbsNoIntegralHeight,
		0, 0, 0, 0, parent, 0, instance)
	return ListBox(hwnd), err
}

func (l ListBox) send(msg uint32, wParam, lParam uintptr) uintptr {
	r, _, _ := procSendMessageW.Call(uintptr(l), uintptr(msg), wParam, lParam)
	return r
}

// sendText sends a message that takes a row's text.
func (l ListBox) sendText(msg uint32, wParam uintptr, text string) error {
	p, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return err
	}
	r, _, err := procSendMessageW.Call(uintptr(l), uintptr(msg), wParam, uintptr(unsafe.Pointer(p)))
	if n := int32(r); n < 0 && n >= listBoxFirstError {
		return callErr("SendMessageW (list box)", err)
	}
	return nil
}

// Row is a list box row: what screen readers read, and its height in pixels, at
// most MaxRowHeight.
type Row struct {
	Text   string
	Height int
}

// MaxRowHeight is the highest a list box lets a row be.
const MaxRowHeight = 255

// SetRows replaces all rows, leaving none chosen.
func (l ListBox) SetRows(rows []Row) error {
	l.send(lbResetContent, 0, 0)
	for i, r := range rows {
		if err := l.sendText(lbAddString, 0, r.Text); err != nil {
			return err
		}
		l.send(lbSetItemHeight, uintptr(i), uintptr(r.Height))
	}
	return nil
}

// SetRow changes row i and draws it again. It stays chosen if it was.
func (l ListBox) SetRow(i int, r Row) error {
	// A list box can't change a row, only replace it. Drawing waits until
	// that's done, so the rows below don't jump.
	chosen := l.Chosen()
	l.send(wmSetRedraw, 0, 0)
	l.send(lbDeleteString, uintptr(i), 0)
	err := l.sendText(lbInsertString, uintptr(i), r.Text)
	l.send(lbSetItemHeight, uintptr(i), uintptr(r.Height))
	l.Choose(chosen)
	l.send(wmSetRedraw, 1, 0)
	l.Redraw()
	return err
}

// Redraw draws every row again.
func (l ListBox) Redraw() {
	procInvalidateRect.Call(uintptr(l), 0, 0)
}

// Chosen is the chosen row, or -1.
func (l ListBox) Chosen() int {
	return int(int32(l.send(lbGetCurSel, 0, 0)))
}

// Choose makes row i the chosen one, or none if i is -1.
func (l ListBox) Choose(i int) {
	row := noRow
	if i >= 0 {
		row = uintptr(i)
	}
	l.send(lbSetCurSel, row, 0)
}

// Move places the list box in its parent.
func (l ListBox) Move(x, y, w, h int) {
	procMoveWindow.Call(uintptr(l), uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0)
}

// DrawRow answers WM_DRAWITEM: draw gets the row, whether it's chosen, and how
// far down the list box it starts.
func DrawRow(lParam uintptr, font windows.Handle, draw func(c Canvas, row, top int, chosen bool)) {
	// Windows passes a pointer as a number; go vet only allows turning it back
	// this way.
	d := *(**DRAWITEMSTRUCT)(unsafe.Pointer(&lParam))
	if int32(d.ItemID) < 0 {
		return // an empty list box asks for row -1, to show it has the focus
	}
	withFont(d.Hdc, font, func(c Canvas) {
		draw(c, int(d.ItemID), int(d.Item.Top), d.ItemState&odsSelected != 0)
	})
}

// SetWindowText sets a window's title, which for a control is what screen
// readers call it.
func SetWindowText(hwnd windows.HWND, text string) {
	if p, err := windows.UTF16PtrFromString(text); err == nil {
		procSetWindowTextW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(p)))
	}
}

// Subclass has proc (from windows.NewCallback) get a window's messages first.
// It returns the window's own procedure, for CallWindowProc.
func Subclass(hwnd windows.HWND, proc uintptr) (old uintptr, err error) {
	r, _, err := procSetWindowLongPtrW.Call(uintptr(hwnd), gwlpWndProc, proc)
	if r == 0 {
		return 0, callErr("SetWindowLongPtrW", err)
	}
	return r, nil
}

// CallWindowProc passes a message on to the procedure Subclass returned.
func CallWindowProc(old uintptr, hwnd windows.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	r, _, _ := procCallWindowProcW.Call(old, uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

// SetFocus gives a window of the active window the keyboard.
func SetFocus(hwnd windows.HWND) {
	procSetFocus.Call(uintptr(hwnd))
}

// NotifyMouseLeave has Windows send WM_MOUSELEAVE once, when the mouse leaves
// hwnd.
func NotifyMouseLeave(hwnd windows.HWND) {
	t := TRACKMOUSEEVENT{Flags: tmeLeave, HwndTrack: hwnd}
	t.CbSize = uint32(unsafe.Sizeof(t))
	procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&t)))
}
