package tray

import (
	"fmt"
	"slices"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/art"
	"github.com/RyanDBurke/blip/internal/overview"
	"github.com/RyanDBurke/blip/internal/win"
)

// Blip doesn't look asleep before he knows which sessions there are.
func TestNoIconsBeforeFirstList(t *testing.T) {
	blip := newTestTray(t)
	blip.taskbarCreated = 0xC123
	blip.message(0, win.WM_SETTINGCHANGE, 0, 0)
	blip.message(0, blip.taskbarCreated, 0, 0)
	if len(blip.desk.icons) != 0 {
		t.Errorf("%d icons before the first list", len(blip.desk.icons))
	}
	if blip.show(nil); blip.desk.tip(1) != "No sessions open: Sleeping" {
		t.Errorf("no sessions: %q", blip.desk.tip(1))
	}
}

// However many lists arrive before the window gets to them, it's told once and
// shows the newest.
func TestDeliver(t *testing.T) {
	blip := newTestTray(t)
	refresh := []string{fmt.Sprintf("post %#x", wmRefresh)}
	for n := range 4 {
		blip.deliver(sessions(n))
	}
	if got := blip.desk.done(); !slices.Equal(got, refresh) {
		t.Errorf("4 lists: %q, want %q", got, refresh)
	}
	blip.message(0, wmRefresh, 0, 0)
	if len(blip.desk.icons) != 3 {
		t.Errorf("%d icons, want the newest list's 3", len(blip.desk.icons))
	}
	blip.desk.done()
	if blip.deliver(sessions(1)); !slices.Equal(blip.desk.calls, refresh) {
		t.Errorf("the next list: %q, want %q", blip.desk.calls, refresh)
	}
}

// If Windows doesn't take the message, the next list posts another. Otherwise the
// dots would never change again.
func TestDeliverAfterFailedPost(t *testing.T) {
	blip := newTestTray(t)
	posts := 0
	blip.desk.post = func(uint32) error { posts++; return errFake }
	blip.deliver(sessions(1))
	blip.desk.post = func(uint32) error { posts++; return nil }
	blip.deliver(sessions(2))
	blip.message(0, wmRefresh, 0, 0)
	if posts != 2 || len(blip.desk.icons) != 2 {
		t.Errorf("%d posts and %d icons, want 2 of each", posts, len(blip.desk.icons))
	}
}

// While the disk is stuck, clicks, the menu and the blinking go on with the
// sessions known so far. The lists come from another goroutine, as in Run.
func TestStuckSource(t *testing.T) {
	blip := newTestWindow(t)
	stuck, release, ended := make(chan struct{}), make(chan struct{}), make(chan struct{})
	blip.src = fakeSource(func(changed func([]overview.Entry)) {
		defer close(ended)
		changed(sessions(3))
		close(stuck)
		<-release
		changed(sessions(1))
	})
	pump := pumpMessages(t, blip)
	blip.watch()
	defer func() { <-ended }()
	pump("the first list", func() bool { return len(blip.desk.icons) == 3 })
	<-stuck

	blip.event(2, win.NIN_SELECT)
	if !slices.Equal(*blip.opened, []string{"s1"}) {
		t.Errorf("a click opened %q, want s1", *blip.opened)
	}
	blip.message(0, win.WM_TIMER, pulseTimer, 0)
	if blip.desk.icons[1].HIcon != blip.picture(art.Working, true) {
		t.Error("the dot didn't blink")
	}
	blip.event(1, win.WM_CONTEXTMENU)
	if l := &blip.list; !l.open || len(l.rows) != 3+len(settingRows(settings{})) {
		t.Errorf("menu open %v, with %d rows", l.open, len(l.rows))
	}

	close(release)
	pump("the next list", func() bool { return len(blip.desk.icons) == 1 })
}

// pumpMessages makes a hidden window for blip, and returns a function that handles
// its messages, as Run does, until done.
func pumpMessages(t *testing.T, blip testTray) func(what string, done func() bool) {
	t.Helper()
	class := windows.StringToUTF16Ptr("BlipTestWindow")
	if _, err := win.RegisterClassEx(&win.WNDCLASSEXW{WndProc: windows.NewCallback(wndProc), ClassName: class}); err != nil {
		t.Fatal(err)
	}
	hwnd, err := win.CreateWindowEx(0, class, nil, 0, 0, 0, 0, 0, 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	blip.hwnd = hwnd
	blip.desk.post = func(msg uint32) error { return win.PostMessage(hwnd, msg, 0, 0) }
	const wake = 99 // a timer, so that waiting for a message always ends
	if err := win.SetTimer(hwnd, wake, 10); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		running := current
		current = nil // or it would tell this thread's next message loop to quit
		if err := win.DestroyWindow(hwnd); err != nil {
			t.Error(err)
		}
		current = running
		unregister := windows.NewLazySystemDLL("user32.dll").NewProc("UnregisterClassW")
		if r, _, err := unregister.Call(uintptr(unsafe.Pointer(class)), 0); r == 0 {
			t.Error(err)
		}
	})
	return func(what string, done func() bool) {
		t.Helper()
		var msg win.MSG
		for end := time.Now().Add(10 * time.Second); !done(); {
			if time.Now().After(end) {
				t.Fatalf("%s never came", what)
			}
			if ok, err := win.GetMessage(&msg); !ok || err != nil {
				t.Fatalf("no message: %v, %v", ok, err)
			}
			win.DispatchMessage(&msg)
		}
	}
}
