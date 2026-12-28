package tray

import (
	"os"
	"runtime"
	"slices"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/overview"
	"github.com/RyanDBurke/blip/internal/session"
	"github.com/RyanDBurke/blip/internal/win"
)

// offScreen is a screen no one has, so that the tests' lists aren't seen.
var offScreen = rect(-9000, -9000, -7080, -7968)

// openTestList shows a real list, off screen and without the focus, for four
// sessions: s0, s1, s2 (which can't be opened) and s3.
func openTestList(t *testing.T) {
	t.Helper()
	// A session that can't be found is logged: not in the real log.
	t.Setenv("LOCALAPPDATA", t.TempDir())

	// Only the thread that made a window can use it, and the next test may run
	// on another. So each makes its own window, and destroys it.
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	makeList(0)
	if list.hwnd == 0 {
		t.Fatal("the list's window couldn't be made")
	}
	t.Cleanup(func() {
		closeList()
		if err := win.DestroyWindow(list.hwnd); err != nil {
			t.Error(err)
		}
		list.hwnd = 0
		// makeList registers the class again.
		unregister := windows.NewLazySystemDLL("user32.dll").NewProc("UnregisterClassW")
		if r, _, err := unregister.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(listClass))), 0); r == 0 {
			t.Error(err)
		}
	})
	entries := sessions(4)
	for i := range entries {
		entries[i].ClaudePID = noProcess
	}
	entries[2].ClaudePID = 0
	icon := rect(-8000, -7960, -7976, -7928)
	if err := showList(icon, offScreen, entries); err != nil {
		t.Fatal(err)
	}
}

// noProcess is a process ID that Windows never gives out (they're multiples of
// four), so clicking its session finds no window.
const noProcess = 0xFFFFFFF1

// point is a mouse message's lParam for the middle of row i.
func point(i int) uintptr {
	return uintptr((i*list.rowHeight+list.rowHeight/2)<<16 | 20)
}

// send gives the list box a message, as Windows would.
func send(msg uint32, wParam, lParam uintptr) {
	if msg == win.WM_MOUSEMOVE {
		list.mouse.X-- // the real mouse doesn't move here
	}
	boxProc(windows.HWND(list.box), msg, wParam, lParam)
}

func click(i int) {
	send(win.WM_LBUTTONDOWN, 0, point(i))
	send(win.WM_LBUTTONUP, 0, point(i))
}

func TestListMouse(t *testing.T) {
	openTestList(t)
	if windows.GetForegroundWindow() == list.hwnd {
		t.Error("it took the focus")
	}
	if got := list.box.Chosen(); got != -1 {
		t.Errorf("row %d is highlighted before the mouse is there", got)
	}
	send(win.WM_MOUSEMOVE, 0, point(1))
	if got := list.box.Chosen(); got != 1 {
		t.Errorf("row %d is highlighted with the mouse on row 1", got)
	}
	send(win.WM_MOUSELEAVE, 0, 0)
	if got := list.box.Chosen(); got != -1 {
		t.Errorf("row %d is highlighted once the mouse has left", got)
	}
	if got := listProc(list.hwnd, win.WM_MOUSEACTIVATE, 0, 0); got != win.MA_NOACTIVATE {
		t.Errorf("a click would take the focus (%d)", got)
	}
	send(win.WM_LBUTTONUP, 0, point(0))
	if !list.open {
		t.Error("letting go of the button opened a row that wasn't pressed")
	}
	click(2)
	if !list.open {
		t.Error("clicking a grayed row closed the list")
	}
	click(1)
	if list.open {
		t.Error("clicking a row left the list open")
	}
}

func TestListKeys(t *testing.T) {
	openTestList(t)
	list.focused = true // without really taking it from whoever runs the tests
	list.box.Choose(0)
	down := func(key uintptr) { send(win.WM_KEYDOWN, key, 0) }
	const vkEnd, vkUp, vkDown = 0x23, 0x26, 0x28
	for _, tt := range []struct {
		name string
		key  uintptr
		want int
	}{{"Down", vkDown, 1}, {"Down", vkDown, 2}, {"End", vkEnd, 3}, {"Down at the end", vkDown, 3}, {"Up", vkUp, 2}} {
		if down(tt.key); list.box.Chosen() != tt.want {
			t.Errorf("%s: row %d is chosen, want %d", tt.name, list.box.Chosen(), tt.want)
		}
	}
	if down(win.VK_RETURN); !list.open {
		t.Error("Enter on a grayed row closed the list")
	}
	send(win.WM_MOUSELEAVE, 0, 0)
	if got := list.box.Chosen(); got != 2 {
		t.Errorf("the mouse leaving changed the chosen row to %d", got)
	}
	boxProc(windows.HWND(list.box), win.WM_MOUSEMOVE, 0, point(0))
	list.mouse, _ = win.GetCursorPos()
	list.box.Choose(1)
	if send(win.WM_KEYDOWN, win.VK_RETURN, win.KF_REPEAT); !list.open {
		t.Error("holding Enter down opened a row")
	}
	if down(win.VK_RETURN); list.open {
		t.Error("Enter left the list open")
	}
}

func TestListEsc(t *testing.T) {
	openTestList(t)
	list.focused = true
	if send(win.WM_KEYDOWN, win.VK_ESCAPE, 0); list.open {
		t.Error("Esc left the list open")
	}
}

// A click on the icon of an open list first takes the focus from the list, and
// only then arrives. It must close the list, not open it again.
func TestListLosesFocus(t *testing.T) {
	openTestList(t)
	list.slot = 3
	listProc(list.hwnd, win.WM_ACTIVATE, win.WA_INACTIVE, 0)
	if !list.open {
		t.Fatal("a list that didn't have the focus closed")
	}
	list.focused = true
	listProc(list.hwnd, win.WM_ACTIVATE, win.WA_INACTIVE, 0)
	if list.open {
		t.Fatal("losing the focus left the list open")
	}
	if closedByClick(1) {
		t.Error("a click on another icon was ignored")
	}

	list.lostAt = time.Now()
	if !closedByClick(3) {
		t.Error("the click that closed the list would open it again")
	}
	if closedByClick(3) {
		t.Error("the next click was ignored too")
	}
	list.lostAt = time.Now().Add(-reclick)
	if closedByClick(3) {
		t.Error("a click long after was ignored")
	}
}

func TestListUpdates(t *testing.T) {
	openTestList(t)
	list.box.Choose(1)
	size := list.rect
	now := sessions(4)
	now[1].State = session.Needs
	now[1].Title = "a much longer title than any the list had when it opened"
	now = slices.Delete(now, 0, 1) // s0 has closed
	setListRows(now)
	if got := list.box.Chosen(); got != 1 {
		t.Errorf("row %d is chosen, want 1 still", got)
	}
	if got, want := list.rows[1].text(), now[0].Title+", Needs your input"; got != want {
		t.Errorf("row 1 is %q, want %q", got, want)
	}
	if list.rect != size {
		t.Errorf("the list went from %+v to %+v", size, list.rect)
	}
	if click(0); !list.open {
		t.Error("clicking a closed session closed the list")
	}
}

// "+N more" isn't cut short, however short the titles are.
func TestListMoreFits(t *testing.T) {
	openTestList(t)
	closeList()
	entries := sessions(40)
	for i := range entries {
		entries[i].Title = "a"
	}
	if err := showList(rect(-8000, -7960, -7976, -7928), offScreen, entries); err != nil {
		t.Fatal(err)
	}
	if list.more == 0 {
		t.Fatal("all 40 sessions fit")
	}
	win.Measure(list.hwnd, list.font, func(c win.Canvas) {
		if w, _ := c.TextSize(overview.More(list.more)); w > moreWidth() {
			t.Errorf("%q takes %d px and has %d", overview.More(list.more), w, moreWidth())
		}
	})
}

// Moving away from a list opened by hovering closes it, but not at once.
func TestListMouseAway(t *testing.T) {
	openTestList(t)
	list.byMouse = true // the real mouse can't be off screen
	checkMouse()
	if !list.open || list.away.IsZero() {
		t.Fatalf("open %v, away since %v just after the mouse left", list.open, list.away)
	}
	list.icon, list.away = rect(-1<<30, -1<<30, 1<<30, 1<<30), time.Now().Add(-time.Hour)
	if checkMouse(); !list.open || !list.away.IsZero() {
		t.Errorf("open %v, away since %v with the mouse back", list.open, list.away)
	}
	list.icon, list.away = rect(0, 0, 0, 0), time.Now().Add(-hoverGrace)
	if checkMouse(); list.open {
		t.Error("the list stayed open")
	}
}

func TestMain(m *testing.M) {
	_ = win.SetPerMonitorDPIAware() // as blip-tray does
	os.Exit(m.Run())
}
