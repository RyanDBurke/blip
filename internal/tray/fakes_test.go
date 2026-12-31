package tray

import (
	"errors"
	"fmt"
	"image/color"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/art"
	"github.com/RyanDBurke/blip/internal/overview"
	"github.com/RyanDBurke/blip/internal/setup"
	"github.com/RyanDBurke/blip/internal/win"
)

// testTray is a Tray with a made-up desktop, settings and sessions, so that the
// tests don't touch the real ones.
type testTray struct {
	*Tray
	desk   *fakeDesktop
	prefs  *fakePreferences
	opened *[]string // the sessions brought forward, by ID
}

// newTestTray makes a testTray with the default settings, without any window.
func newTestTray(t *testing.T) testTray {
	t.Helper()
	t.Setenv("LOCALAPPDATA", t.TempDir()) // errors go in a log there, not the real one
	blip := testTray{
		desk: &fakeDesktop{icons: map[uint32]win.NOTIFYICONDATAW{}, names: map[uint32]string{}, dpi: 96},
		prefs: &fakePreferences{perSession: true, zoom: 100,
			blink: map[setup.Color]bool{setup.Red: true, setup.Yellow: true}},
		opened: &[]string{},
	}
	blip.Tray = New(nil)
	blip.Tray.desk, blip.Tray.prefs = blip.desk, blip.prefs
	blip.open = func(e overview.Entry) { *blip.opened = append(*blip.opened, e.ID) }
	blip.loadSettings()
	blip.dpi = blip.screenDPI()
	icons, err := blip.makeIcons()
	if err != nil {
		t.Fatal(err)
	}
	blip.icons = icons
	t.Cleanup(func() { blip.icons.Destroy() })
	return blip
}

// event sends the hidden window a message about tray icon id, as Windows would.
func (blip testTray) event(id int, what uint32) {
	blip.message(0, wmTray, 0, uintptr(id)<<16|uintptr(what))
}

// picture is the tray icon for a state's dot, bright or dim.
func (blip testTray) picture(s art.State, dim bool) windows.Handle {
	return blip.icons.Get(art.Dots{Front: s}, dim, false)
}

// show gives blip new sessions, as its source would.
func (blip testTray) show(entries []overview.Entry) {
	blip.arrived.Store(&entries)
	blip.message(0, wmRefresh, 0, 0)
}

// fakeSource is a source whose Watch is a function.
type fakeSource func(changed func([]overview.Entry))

func (watch fakeSource) Watch(changed func([]overview.Entry)) { watch(changed) }

// fakeDesktop has a taskbar that answers as the real one does, and writes down
// what it's asked to do.
type fakeDesktop struct {
	icons  map[uint32]win.NOTIFYICONDATAW // in the tray now, by ID
	names  map[uint32]string              // what screen readers call the ones that aren't hidden
	broken bool                           // the taskbar isn't ready: every change fails
	noHide bool                           // hiding an icon fails
	noShow bool                           // showing a hidden one fails
	reader bool                           // a screen reader is running
	onBar  bool                           // the taskbar has the keyboard
	calls  []string                       // such as "add 1", "start timer"
	dpi    int

	post   func(msg uint32) error // if set, posts a message to Blip's window
	refuse bool                   // Windows won't give Blip the foreground
	menu   []menuItem             // the last Windows menu shown
	pick   int                    // what the user chooses in it
}

var errFake = errors.New("made up")

func (d *fakeDesktop) did(format string, args ...any) {
	d.calls = append(d.calls, fmt.Sprintf(format, args...))
}

// done returns what the desktop was asked to do since the last time.
func (d *fakeDesktop) done() []string {
	calls := d.calls
	d.calls = nil
	return calls
}

func (d *fakeDesktop) NotifyIcon(message uint32, nid *win.NOTIFYICONDATAW) error {
	did := map[uint32]string{win.NIM_ADD: "add", win.NIM_MODIFY: "change", win.NIM_DELETE: "remove", win.NIM_SETVERSION: "version"}[message]
	hide := nid.UFlags&win.NIF_STATE != 0 && nid.DwState&nid.DwStateMask&win.NIS_HIDDEN != 0
	show := nid.UFlags&win.NIF_STATE != 0 && !hide
	if hide {
		did = "hide"
	} else if show {
		did = "show"
	}
	d.did("%s %d", did, nid.UID)
	// Windows adds only an icon that isn't there, and changes only one that is.
	if _, there := d.icons[nid.UID]; d.broken || there == (message == win.NIM_ADD) {
		return errFake
	}
	if hide && d.noHide || show && d.noShow {
		return errFake
	}
	// Windows names an icon when it's added or shown again, and not when its
	// text changes.
	if _, named := d.names[nid.UID]; message == win.NIM_ADD || show && !named {
		d.names[nid.UID] = windows.UTF16ToString(nid.SzTip[:])
	}
	switch {
	case hide:
		delete(d.names, nid.UID)
	case message == win.NIM_ADD, message == win.NIM_MODIFY:
		d.icons[nid.UID] = *nid
	case message == win.NIM_DELETE:
		delete(d.icons, nid.UID)
		delete(d.names, nid.UID)
	}
	return nil
}

func (d *fakeDesktop) IconRect(_ windows.HWND, id uint32) (windows.Rect, error) {
	if _, there := d.icons[id]; !there {
		return windows.Rect{}, errFake
	}
	return testIcon, nil
}

func (d *fakeDesktop) WorkArea(windows.Rect) (windows.Rect, error) { return offScreen, nil }
func (d *fakeDesktop) ScreenDPI() (int, error)                     { return d.dpi, nil }
func (d *fakeDesktop) ScreenReader() bool                          { return d.reader }
func (d *fakeDesktop) TaskbarFocused() bool                        { return d.onBar }
func (d *fakeDesktop) SetTimer(windows.HWND, uintptr, uint32)      { d.did("start timer") }
func (d *fakeDesktop) KillTimer(windows.HWND, uintptr)             { d.did("stop timer") }

func (d *fakeDesktop) PostMessage(_ windows.HWND, msg uint32, _, _ uintptr) error {
	if d.post != nil {
		return d.post(msg)
	}
	d.did("post %#x", msg)
	return nil
}

func (d *fakeDesktop) TakeForeground(windows.HWND) bool { return !d.refuse }
func (d *fakeDesktop) SetFocus(windows.HWND)            {}

func (d *fakeDesktop) PickFromMenu(_ windows.HWND, items []menuItem) int {
	d.menu = items
	return d.pick
}

// tip is the hover text of tray icon id, or "" if it isn't there.
func (d *fakeDesktop) tip(id uint32) string {
	nid := d.icons[id]
	return windows.UTF16ToString(nid.SzTip[:])
}

// fakePreferences keeps the settings in memory.
type fakePreferences struct {
	perSession, startup bool
	blink               map[setup.Color]bool
	zoom                int
	lightBar            bool
	broken              bool // nothing can be saved
}

// save changes a setting with change, unless p is broken.
func (p *fakePreferences) save(change func()) error {
	if p.broken {
		return errFake
	}
	change()
	return nil
}

func (p *fakePreferences) IconPerSession() bool { return p.perSession }
func (p *fakePreferences) SetIconPerSession(on bool) error {
	return p.save(func() { p.perSession = on })
}
func (p *fakePreferences) Blinks(c setup.Color) bool { return p.blink[c] }
func (p *fakePreferences) SetBlinks(c setup.Color, on bool) error {
	return p.save(func() { p.blink[c] = on })
}
func (p *fakePreferences) Zoom() int                     { return p.zoom }
func (p *fakePreferences) SetZoom(percent int) error     { return p.save(func() { p.zoom = percent }) }
func (p *fakePreferences) StartsWithWindows(string) bool { return p.startup }
func (p *fakePreferences) SetStartWithWindows(_ string, on bool) error {
	return p.save(func() { p.startup = on })
}
func (p *fakePreferences) PinOnce(string, uint32) bool { return true }
func (p *fakePreferences) LightTaskbar() bool          { return p.lightBar }
func (p *fakePreferences) LightApps() bool             { return false }
func (p *fakePreferences) Accent(bool) color.NRGBA     { return color.NRGBA{0x4C, 0xC2, 0xFF, 0xFF} }
