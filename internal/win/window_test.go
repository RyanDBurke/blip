package win

import (
	"os"
	"runtime"
	"sync"
	"testing"

	"golang.org/x/sys/windows"
)

// Several searches at once each get their own answer, and only a window that
// can be seen counts.
func TestWindowOf(t *testing.T) {
	// Only the thread that made a window can destroy it.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// A class Windows has already. Off screen, so it isn't seen.
	hwnd, err := CreateWindowEx(wsExToolWindow, windows.StringToUTF16Ptr("STATIC"), nil, wsPopup,
		-9000, -9000, 10, 10, 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer DestroyWindow(hwnd)

	me := uint32(os.Getpid())
	const noProcess = 0xFFFFFFF1 // process IDs are multiples of four
	search := func(want windows.HWND) {
		t.Helper()
		var searches sync.WaitGroup
		for i := range 8 {
			pid, want := me, want
			if i%2 == 1 {
				pid, want = noProcess, 0
			}
			searches.Go(func() {
				for range 20 {
					if got := WindowOf(pid); got != want {
						t.Errorf("process %d: window %#x, want %#x", pid, got, want)
					}
				}
			})
		}
		searches.Wait()
	}
	search(0) // hidden
	if err := ShowAt(hwnd, -9000, -9000, 10, 10); err != nil {
		t.Fatal(err)
	}
	search(hwnd)

	// Go moves a goroutine's stack when it runs out of room, which can be while
	// Windows is calling back. Starting from many depths makes sure it is in some.
	for depth := range 200 {
		var got windows.HWND
		var search sync.WaitGroup
		search.Go(func() { got = windowOfAt(depth, me) }) // a new, small stack
		search.Wait()
		if got != hwnd {
			t.Errorf("%d calls deep: window %#x, want %#x", depth, got, hwnd)
		}
	}
}

// windowOfAt is WindowOf, called depth calls deep.
//
//go:noinline
func windowOfAt(depth int, pid uint32) windows.HWND {
	if depth == 0 {
		return WindowOf(pid)
	}
	return windowOfAt(depth-1, pid)
}
