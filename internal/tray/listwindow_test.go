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

// testIcon is where every tray icon is, on that screen's taskbar.
var testIcon = rect(-8000, -7960, -7976, -7928)

// openTestList shows a real list, off screen and without the focus, for four
// sessions: s0, s1, s2 (which can't be opened) and s3.
func openTestList(t *testing.T) testTray {
	t.Helper()
	return openTestWindow(t, false)
}

// openTestMenu is openTestList for the menu. The settings are below the
// sessions.
func openTestMenu(t *testing.T) testTray {
	t.Helper()
	return openTestWindow(t, true)
}

func openTestWindow(t *testing.T, menu bool) testTray {
	t.Helper()
	blip := newTestWindow(t)
	entries := sessions(4)
	entries[2].ClaudePID = 0
	if err := blip.showList(testIcon, offScreen, entries, menu); err != nil {
		t.Fatal(err)
	}
	return blip
}

// newTestWindow is newTestTray with the session list's window, not open yet.
func newTestWindow(t *testing.T) testTray {
	t.Helper()
	// Only the thread that made a window can use it, and the next test may run
	// on another. So each makes its own window, and destroys it.
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	blip := newTestTray(t)
	current = blip.Tray
	blip.list.makeList(0)
	if blip.list.hwnd == 0 {
		t.Fatal("the list's window couldn't be made")
	}
	t.Cleanup(func() {
		blip.list.closeList()
		if err := win.DestroyWindow(blip.list.hwnd); err != nil {
			t.Error(err)
		}
		current = nil
		// makeList registers the class again.
		unregister := windows.NewLazySystemDLL("user32.dll").NewProc("UnregisterClassW")
		if r, _, err := unregister.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(listClass))), 0); r == 0 {
			t.Error(err)
		}
	})
	return blip
}

// point is a mouse message's lParam for the middle of row i.
func (blip testTray) point(i int) uintptr {
	return uintptr((i*blip.list.rowHeight+blip.list.rowHeight/2)<<16 | 20)
}

// send gives the list box a message, as Windows would.
func (blip testTray) send(msg uint32, wParam, lParam uintptr) {
	if msg == win.WM_MOUSEMOVE {
		blip.list.mouse.X-- // the real mouse doesn't move here
	}
	boxProc(windows.HWND(blip.list.box), msg, wParam, lParam)
}

func (blip testTray) click(i int) {
	blip.send(win.WM_LBUTTONDOWN, 0, blip.point(i))
	blip.send(win.WM_LBUTTONUP, 0, blip.point(i))
}

func TestListMouse(t *testing.T) {
	blip := openTestList(t)
	if windows.GetForegroundWindow() == blip.list.hwnd {
		t.Error("it took the focus")
	}
	if got := blip.list.box.Chosen(); got != -1 {
		t.Errorf("row %d is highlighted before the mouse is there", got)
	}
	blip.send(win.WM_MOUSEMOVE, 0, blip.point(1))
	if got := blip.list.box.Chosen(); got != 1 {
		t.Errorf("row %d is highlighted with the mouse on row 1", got)
	}
	blip.send(win.WM_MOUSELEAVE, 0, 0)
	if got := blip.list.box.Chosen(); got != -1 {
		t.Errorf("row %d is highlighted once the mouse has left", got)
	}
	if got := listProc(blip.list.hwnd, win.WM_MOUSEACTIVATE, 0, 0); got != win.MA_NOACTIVATE {
		t.Errorf("a click would take the focus (%d)", got)
	}
	blip.send(win.WM_LBUTTONUP, 0, blip.point(0))
	if !blip.list.open {
		t.Error("letting go of the button opened a row that wasn't pressed")
	}
	blip.click(2)
	if !blip.list.open {
		t.Error("clicking a grayed row closed the list")
	}
	blip.click(1)
	if blip.list.open {
		t.Error("clicking a row left the list open")
	}
	if !slices.Equal(*blip.opened, []string{"s1"}) {
		t.Errorf("clicking row 1 opened %q, want s1", *blip.opened)
	}
}

func TestListKeys(t *testing.T) {
	blip := openTestList(t)
	blip.list.focused = true // without really taking it from whoever runs the tests
	blip.list.box.Choose(0)
	down := func(key uintptr) { blip.send(win.WM_KEYDOWN, key, 0) }
	const vkEnd, vkUp, vkDown = 0x23, 0x26, 0x28
	for _, tt := range []struct {
		name string
		key  uintptr
		want int
	}{{"Down", vkDown, 1}, {"Down", vkDown, 2}, {"End", vkEnd, 3}, {"Down at the end", vkDown, 3}, {"Up", vkUp, 2}} {
		if down(tt.key); blip.list.box.Chosen() != tt.want {
			t.Errorf("%s: row %d is chosen, want %d", tt.name, blip.list.box.Chosen(), tt.want)
		}
	}
	if down(win.VK_RETURN); !blip.list.open {
		t.Error("Enter on a grayed row closed the list")
	}
	blip.send(win.WM_MOUSELEAVE, 0, 0)
	if got := blip.list.box.Chosen(); got != 2 {
		t.Errorf("the mouse leaving changed the chosen row to %d", got)
	}
	boxProc(windows.HWND(blip.list.box), win.WM_MOUSEMOVE, 0, blip.point(0))
	blip.list.mouse, _ = win.GetCursorPos()
	blip.list.box.Choose(1)
	if blip.send(win.WM_KEYDOWN, win.VK_RETURN, win.KF_REPEAT); !blip.list.open {
		t.Error("holding Enter down opened a row")
	}
	if down(win.VK_RETURN); blip.list.open {
		t.Error("Enter left the list open")
	}
	if !slices.Equal(*blip.opened, []string{"s1"}) {
		t.Errorf("Enter on row 1 opened %q, want s1", *blip.opened)
	}
}

func TestListEsc(t *testing.T) {
	blip := openTestList(t)
	blip.list.focused = true
	if blip.send(win.WM_KEYDOWN, win.VK_ESCAPE, 0); blip.list.open {
		t.Error("Esc left the list open")
	}
}

// A click on the icon of an open list first takes the focus from the list, and
// only then arrives. It must close the list, not open it again.
func TestListLosesFocus(t *testing.T) {
	blip := openTestList(t)
	blip.list.slot = 3
	listProc(blip.list.hwnd, win.WM_ACTIVATE, win.WA_INACTIVE, 0)
	if !blip.list.open {
		t.Fatal("a list that didn't have the focus closed")
	}
	blip.list.focused = true
	listProc(blip.list.hwnd, win.WM_ACTIVATE, win.WA_INACTIVE, 0)
	if blip.list.open {
		t.Fatal("losing the focus left the list open")
	}
	if blip.list.closedByClick(1) {
		t.Error("a click on another icon was ignored")
	}

	blip.list.lostAt = time.Now()
	if !blip.list.closedByClick(3) {
		t.Error("the click that closed the list would open it again")
	}
	if blip.list.closedByClick(3) {
		t.Error("the next click was ignored too")
	}
	blip.list.lostAt = time.Now().Add(-reclick)
	if blip.list.closedByClick(3) {
		t.Error("a click long after was ignored")
	}
}

func TestListUpdates(t *testing.T) {
	blip := openTestList(t)
	blip.list.box.Choose(1)
	size := blip.list.rect
	now := sessions(4)
	now[1].State = session.Needs
	now[1].Title = "a much longer title than any the list had when it opened"
	now = slices.Delete(now, 0, 1) // s0 has closed
	blip.list.setListRows(now)
	if got := blip.list.box.Chosen(); got != 1 {
		t.Errorf("row %d is chosen, want 1 still", got)
	}
	if got, want := blip.list.rows[1].text(), now[0].Title+", Needs your input"; got != want {
		t.Errorf("row 1 is %q, want %q", got, want)
	}
	if blip.list.rect != size {
		t.Errorf("the list went from %+v to %+v", size, blip.list.rect)
	}
	if blip.click(0); !blip.list.open {
		t.Error("clicking a closed session closed the list")
	}
}

// "+N more" isn't cut short, however short the titles are.
func TestListMoreFits(t *testing.T) {
	blip := openTestList(t)
	blip.list.closeList()
	entries := sessions(40)
	for i := range entries {
		entries[i].Title = "a"
	}
	if err := blip.showList(testIcon, offScreen, entries, false); err != nil {
		t.Fatal(err)
	}
	last := blip.list.rows[len(blip.list.rows)-1]
	if last.kind != moreRow {
		t.Fatalf("the last of %d rows is %q", len(blip.list.rows), last.text())
	}
	win.Measure(blip.list.hwnd, blip.list.font, func(c win.Canvas) {
		if w, _ := c.TextSize(last.title); w > blip.list.moreWidth() {
			t.Errorf("%q takes %d px and has %d", last.title, w, blip.list.moreWidth())
		}
	})
}

// rowOf is the menu's row of a kind.
func (blip testTray) rowOf(t *testing.T, k rowKind) int {
	t.Helper()
	i := slices.IndexFunc(blip.list.rows, func(r listRow) bool { return r.kind == k })
	if i < 0 {
		t.Fatalf("no row of kind %d", k)
	}
	return i
}

// at is a mouse message's lParam for x in row i, a number of pixels above its
// bottom.
func (blip testTray) at(x, i, above int) uintptr {
	bottom := 0
	for _, r := range blip.list.rows[:i+1] {
		bottom += blip.list.height(r)
	}
	return uintptr((bottom-above)<<16 | x)
}

func TestMenuMouse(t *testing.T) {
	blip := openTestMenu(t)
	if n := len(blip.list.rows); n != 4+len(settingRows(settings{})) {
		t.Fatalf("%d rows", n)
	}
	dots := blip.rowOf(t, blinkRow)
	for i, s := range blip.list.controls(blinkRow, blip.list.listWidth()) {
		blip.send(win.WM_MOUSEMOVE, 0, blip.at(s.x+s.w/2, dots, 5))
		if blip.list.box.Chosen() != dots || blip.list.rows[dots].part != i+1 {
			t.Errorf("on dot %d: row %d, dot %d", i+1, blip.list.box.Chosen(), blip.list.rows[dots].part)
		}
	}
	blip.send(win.WM_MOUSEMOVE, 0, blip.at(20, dots, 5))
	if blip.list.rows[dots].part != 0 {
		t.Error("a dot is highlighted with the mouse on the title")
	}
	if blip.send(win.WM_LBUTTONDOWN, 0, blip.at(20, dots, 5)); !blip.list.open {
		t.Error("closed as the button went down")
	}
	if blip.send(win.WM_LBUTTONUP, 0, blip.at(20, dots, 5)); !blip.list.open {
		t.Error("clicking a setting's title closed the menu")
	}

	// The line above Exit isn't part of it.
	exit := blip.rowOf(t, exitRow)
	blip.send(win.WM_MOUSEMOVE, 0, blip.at(20, exit, blip.list.rowHeight+1))
	if got := blip.list.box.Chosen(); got != -1 {
		t.Errorf("row %d is highlighted with the mouse on a line", got)
	}
	blip.send(win.WM_LBUTTONDOWN, 0, blip.at(20, exit, blip.list.rowHeight+1))
	if blip.send(win.WM_LBUTTONUP, 0, blip.at(20, exit, blip.list.rowHeight+1)); !blip.list.open {
		t.Error("clicking a line closed the menu")
	}
	blip.click(1)
	if blip.list.open {
		t.Error("clicking a session left the menu open")
	}
}

func TestMenuKeys(t *testing.T) {
	blip := openTestMenu(t)
	blip.list.focused = true
	const vkEnd, vkUp, vkDown = 0x23, 0x26, 0x28
	down := func(key uintptr) { blip.send(win.WM_KEYDOWN, key, 0) }
	dots := blip.rowOf(t, blinkRow)
	blip.list.box.Choose(dots - 1)
	for _, tt := range []struct {
		name string
		key  uintptr
		part int
	}{
		{"Down", vkDown, 1}, {"Left at the first", win.VK_LEFT, 1}, {"Right", win.VK_RIGHT, 2},
		{"Right", win.VK_RIGHT, 3}, {"Right at the last", win.VK_RIGHT, 3}, {"Left", win.VK_LEFT, 2},
	} {
		if down(tt.key); blip.list.box.Chosen() != dots || blip.list.rows[dots].part != tt.part {
			t.Errorf("%s: row %d, dot %d, want row %d, dot %d", tt.name, blip.list.box.Chosen(), blip.list.rows[dots].part, dots, tt.part)
		}
	}
	if down(vkUp); blip.list.box.Chosen() != dots-1 || blip.list.rows[dots].part != 0 {
		t.Errorf("Up: row %d, dot %d", blip.list.box.Chosen(), blip.list.rows[dots].part)
	}
	if down(win.VK_RIGHT); blip.list.box.Chosen() != dots-1 {
		t.Errorf("Right on a switch went to row %d", blip.list.box.Chosen())
	}
	if down(vkEnd); blip.list.box.Chosen() != blip.rowOf(t, exitRow) {
		t.Errorf("End: row %d", blip.list.box.Chosen())
	}
	if down(win.VK_ESCAPE); blip.list.open {
		t.Error("Esc left the menu open")
	}
}

// The menu stays open, with its settings, while sessions come and go.
func TestMenuUpdates(t *testing.T) {
	blip := openTestMenu(t)
	blip.list.focused = true
	n := len(blip.list.rows)
	blip.refreshList(sessions(6)[1:])
	if len(blip.list.rows) != n || blip.list.rows[0].status != overview.Closed || blip.list.rows[n-1].kind != exitRow {
		t.Errorf("%d rows, was %d: %+v", len(blip.list.rows), n, blip.list.rows)
	}
	blip.list.closeList()
	if err := blip.showList(blip.list.icon, offScreen, nil, true); err != nil {
		t.Fatal(err)
	}
	blip.list.focused = true
	if blip.refreshList(sessions(1)); !blip.list.open {
		t.Error("the menu closed when a session started")
	}
}

// With any number of sessions, the menu fits the screen with all its settings.
func TestMenuFits(t *testing.T) {
	blip := openTestMenu(t)
	for _, n := range []int{0, 1, 15, 40} {
		blip.list.closeList()
		if err := blip.showList(blip.list.icon, offScreen, sessions(n), true); err != nil {
			t.Fatal(err)
		}
		if blip.list.rect.Top < offScreen.Top || blip.list.rect.Bottom > offScreen.Bottom {
			t.Errorf("%d sessions: %+v is outside %+v", n, blip.list.rect, offScreen)
		}
		blip.rowOf(t, exitRow)
	}
}

// Moving away from a list opened by hovering closes it, but not at once.
func TestListMouseAway(t *testing.T) {
	blip := openTestList(t)
	blip.list.checkMouse()
	if !blip.list.open || blip.list.away.IsZero() {
		t.Fatalf("open %v, away since %v just after the mouse left", blip.list.open, blip.list.away)
	}
	blip.list.icon, blip.list.away = rect(-1<<30, -1<<30, 1<<30, 1<<30), time.Now().Add(-time.Hour)
	if blip.list.checkMouse(); !blip.list.open || !blip.list.away.IsZero() {
		t.Errorf("open %v, away since %v with the mouse back", blip.list.open, blip.list.away)
	}
	blip.list.icon, blip.list.away = rect(0, 0, 0, 0), time.Now().Add(-hoverGrace)
	if blip.list.checkMouse(); blip.list.open {
		t.Error("the list stayed open")
	}
}

// A list opened by hovering closes by itself even if the mouse was never there.
func TestHoverMouseElsewhere(t *testing.T) {
	blip := newTestWindow(t)
	blip.show(sessions(3))
	blip.event(1, win.NIN_POPUPOPEN)
	l := &blip.list
	if !l.open || l.focused {
		t.Fatalf("open %v, focused %v", l.open, l.focused)
	}
	if l.checkMouse(); !l.open || l.away.IsZero() {
		t.Fatalf("open %v, away since %v at the first check", l.open, l.away)
	}
	l.away = l.away.Add(-hoverGrace)
	if l.checkMouse(); l.open {
		t.Error("the list stayed open")
	}
}

func TestMain(m *testing.M) {
	_ = win.SetPerMonitorDPIAware() // as blip-tray does
	os.Exit(m.Run())
}
