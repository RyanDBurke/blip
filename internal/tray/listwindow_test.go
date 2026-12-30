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
func openTestList(t *testing.T) *Tray {
	t.Helper()
	return openTestWindow(t, false)
}

// openTestMenu is openTestList for the menu. The settings are below the
// sessions. Clicking a switch or a dot would change the real ones.
func openTestMenu(t *testing.T) *Tray {
	t.Helper()
	return openTestWindow(t, true)
}

func openTestWindow(t *testing.T, menu bool) *Tray {
	t.Helper()
	// A session that can't be found is logged: not in the real log.
	t.Setenv("LOCALAPPDATA", t.TempDir())

	// Only the thread that made a window can use it, and the next test may run
	// on another. So each makes its own window, and destroys it.
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	blip := New(nil)
	current = blip
	makeList(0)
	if list.hwnd == 0 {
		t.Fatal("the list's window couldn't be made")
	}
	t.Cleanup(func() {
		closeList()
		if err := win.DestroyWindow(list.hwnd); err != nil {
			t.Error(err)
		}
		list.hwnd, current = 0, nil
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
	if err := blip.showList(icon, offScreen, entries, menu); err != nil {
		t.Fatal(err)
	}
	return blip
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
	blip := openTestList(t)
	closeList()
	entries := sessions(40)
	for i := range entries {
		entries[i].Title = "a"
	}
	if err := blip.showList(rect(-8000, -7960, -7976, -7928), offScreen, entries, false); err != nil {
		t.Fatal(err)
	}
	last := list.rows[len(list.rows)-1]
	if last.kind != moreRow {
		t.Fatalf("the last of %d rows is %q", len(list.rows), last.text())
	}
	win.Measure(list.hwnd, list.font, func(c win.Canvas) {
		if w, _ := c.TextSize(last.title); w > moreWidth() {
			t.Errorf("%q takes %d px and has %d", last.title, w, moreWidth())
		}
	})
}

// rowOf is the menu's row of a kind.
func rowOf(t *testing.T, k rowKind) int {
	t.Helper()
	i := slices.IndexFunc(list.rows, func(r listRow) bool { return r.kind == k })
	if i < 0 {
		t.Fatalf("no row of kind %d", k)
	}
	return i
}

// at is a mouse message's lParam for x in row i, a number of pixels above its
// bottom.
func at(x, i, above int) uintptr {
	bottom := 0
	for _, r := range list.rows[:i+1] {
		bottom += r.height()
	}
	return uintptr((bottom-above)<<16 | x)
}

func TestMenuMouse(t *testing.T) {
	openTestMenu(t)
	if n := len(list.rows); n != 4+len(settingRows(settings{})) {
		t.Fatalf("%d rows", n)
	}
	dots := rowOf(t, blinkRow)
	for i, s := range controls(blinkRow, listWidth()) {
		send(win.WM_MOUSEMOVE, 0, at(s.x+s.w/2, dots, 5))
		if list.box.Chosen() != dots || list.rows[dots].part != i+1 {
			t.Errorf("on dot %d: row %d, dot %d", i+1, list.box.Chosen(), list.rows[dots].part)
		}
	}
	send(win.WM_MOUSEMOVE, 0, at(20, dots, 5))
	if list.rows[dots].part != 0 {
		t.Error("a dot is highlighted with the mouse on the title")
	}
	if send(win.WM_LBUTTONDOWN, 0, at(20, dots, 5)); !list.open {
		t.Error("closed as the button went down")
	}
	if send(win.WM_LBUTTONUP, 0, at(20, dots, 5)); !list.open {
		t.Error("clicking a setting's title closed the menu")
	}

	// The line above Exit isn't part of it.
	exit := rowOf(t, exitRow)
	send(win.WM_MOUSEMOVE, 0, at(20, exit, list.rowHeight+1))
	if got := list.box.Chosen(); got != -1 {
		t.Errorf("row %d is highlighted with the mouse on a line", got)
	}
	send(win.WM_LBUTTONDOWN, 0, at(20, exit, list.rowHeight+1))
	if send(win.WM_LBUTTONUP, 0, at(20, exit, list.rowHeight+1)); !list.open {
		t.Error("clicking a line closed the menu")
	}
	click(1)
	if list.open {
		t.Error("clicking a session left the menu open")
	}
}

func TestMenuKeys(t *testing.T) {
	openTestMenu(t)
	list.focused = true
	const vkEnd, vkUp, vkDown = 0x23, 0x26, 0x28
	down := func(key uintptr) { send(win.WM_KEYDOWN, key, 0) }
	dots := rowOf(t, blinkRow)
	list.box.Choose(dots - 1)
	for _, tt := range []struct {
		name string
		key  uintptr
		part int
	}{
		{"Down", vkDown, 1}, {"Left at the first", win.VK_LEFT, 1}, {"Right", win.VK_RIGHT, 2},
		{"Right", win.VK_RIGHT, 3}, {"Right at the last", win.VK_RIGHT, 3}, {"Left", win.VK_LEFT, 2},
	} {
		if down(tt.key); list.box.Chosen() != dots || list.rows[dots].part != tt.part {
			t.Errorf("%s: row %d, dot %d, want row %d, dot %d", tt.name, list.box.Chosen(), list.rows[dots].part, dots, tt.part)
		}
	}
	if down(vkUp); list.box.Chosen() != dots-1 || list.rows[dots].part != 0 {
		t.Errorf("Up: row %d, dot %d", list.box.Chosen(), list.rows[dots].part)
	}
	if down(win.VK_RIGHT); list.box.Chosen() != dots-1 {
		t.Errorf("Right on a switch went to row %d", list.box.Chosen())
	}
	if down(vkEnd); list.box.Chosen() != rowOf(t, exitRow) {
		t.Errorf("End: row %d", list.box.Chosen())
	}
	if down(win.VK_ESCAPE); list.open {
		t.Error("Esc left the menu open")
	}
}

// The menu stays open, with its settings, while sessions come and go.
func TestMenuUpdates(t *testing.T) {
	blip := openTestMenu(t)
	list.focused = true
	n := len(list.rows)
	blip.refreshList(sessions(6)[1:])
	if len(list.rows) != n || list.rows[0].status != overview.Closed || list.rows[n-1].kind != exitRow {
		t.Errorf("%d rows, was %d: %+v", len(list.rows), n, list.rows)
	}
	closeList()
	if err := blip.showList(list.icon, offScreen, nil, true); err != nil {
		t.Fatal(err)
	}
	list.focused = true
	if blip.refreshList(sessions(1)); !list.open {
		t.Error("the menu closed when a session started")
	}
}

// With any number of sessions, the menu fits the screen with all its settings.
func TestMenuFits(t *testing.T) {
	blip := openTestMenu(t)
	for _, n := range []int{0, 1, 15, 40} {
		closeList()
		if err := blip.showList(list.icon, offScreen, sessions(n), true); err != nil {
			t.Fatal(err)
		}
		if list.rect.Top < offScreen.Top || list.rect.Bottom > offScreen.Bottom {
			t.Errorf("%d sessions: %+v is outside %+v", n, list.rect, offScreen)
		}
		rowOf(t, exitRow)
	}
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
