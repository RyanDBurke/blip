package tray

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/RyanDBurke/blip/internal/art"
	"github.com/RyanDBurke/blip/internal/overview"
	"github.com/RyanDBurke/blip/internal/prefs"
	"github.com/RyanDBurke/blip/internal/session"
	"github.com/RyanDBurke/blip/internal/win"
)

// shows is an icon that shows sessions.
func shows(entries ...overview.Entry) overview.Icon {
	return overview.Icon{Shown: true, Entries: entries}
}

func TestSetSlot(t *testing.T) {
	blip := newTestTray(t)
	working := sessions(1)[0]
	needs, renamed := working, working
	needs.State = session.Needs
	renamed.Title = "renamed"

	// Each step goes on from the one before.
	for _, tt := range []struct {
		name   string
		broken bool // the taskbar isn't ready
		view   overview.Icon
		calls  []string
		tip    string
	}{
		{"never shown", false, overview.Icon{}, nil, ""},
		{"no taskbar yet", true, shows(working), []string{"add 2", "change 2"}, ""},
		{"tried again", false, shows(working), []string{"add 2", "version 2"}, "s0: Thinking"},
		{"the same", false, shows(working), nil, "s0: Thinking"},
		{"another state", false, shows(needs), []string{"change 2"}, "s0: Needs your input"},
		{"another title", false, shows(renamed), []string{"change 2"}, "renamed: Thinking"},
		{"asleep", false, shows(), []string{"change 2"}, "No sessions open: Sleeping"},
		{"not shown", false, overview.Icon{}, []string{"remove 2"}, ""},
		{"still not shown", false, overview.Icon{}, nil, ""},
		{"back again", false, shows(working), []string{"add 2", "version 2"}, "s0: Thinking"},
	} {
		blip.desk.broken = tt.broken
		blip.setSlot(1, tt.view)
		if got := blip.desk.done(); !slices.Equal(got, tt.calls) {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.calls)
		}
		if got := blip.desk.tip(2); got != tt.tip {
			t.Errorf("%s: hover text %q, want %q", tt.name, got, tt.tip)
		}
	}
	if got, want := blip.desk.icons[2].HIcon, blip.picture(art.Working, false); got != want {
		t.Errorf("picture %#x, want %#x", got, want)
	}
}

// Windows can say the taskbar is new when it still has the icons. Adding one
// then fails, and changing it works.
func TestSetSlotAlreadyThere(t *testing.T) {
	blip := newTestTray(t)
	blip.setSlot(0, shows())
	blip.slots[0].added = false
	blip.desk.done()
	blip.setSlot(0, shows())
	if got := blip.desk.done(); !slices.Equal(got, []string{"add 1", "change 1"}) || !blip.slots[0].added {
		t.Errorf("%q, added %v", got, blip.slots[0].added)
	}
}

// With a screen reader running, an icon's name is always its sessions' current
// titles and statuses.
func TestNameFollowsText(t *testing.T) {
	blip := newTestTray(t)
	blip.desk.reader = true
	one, needs, done, renamed := sessions(1), sessions(1), sessions(1), sessions(1)
	needs[0].State, done[0].State, renamed[0].Title = session.Needs, session.Done, "renamed"
	for i, tt := range []struct {
		entries []overview.Entry
		all     bool // one icon for all sessions
		want    string
	}{
		{nil, false, "No sessions open: Sleeping"},
		{one, false, "s0: Thinking"},
		{needs, false, "s0: Needs your input"},
		{done, false, "s0: Done"},
		{renamed, false, "renamed: Thinking"},
		{nil, false, "No sessions open: Sleeping"},
		{one, false, "s0: Thinking"},
		{sessions(2), true, "s0: Thinking\ns1: Thinking"},
		{one, true, "s0: Thinking"},
	} {
		blip.perSession = !tt.all
		blip.show(tt.entries)
		if got := blip.desk.names[1]; got != tt.want {
			t.Errorf("step %d: name %q, want %q", i, got, tt.want)
		}
		if got, want := blip.desk.icons[1].HIcon, blip.currentIcon(0); got != want {
			t.Errorf("step %d: picture %#x, want %#x", i, got, want)
		}
	}
	blip.desk.done()
	if blip.show(one); len(blip.desk.calls) != 0 {
		t.Errorf("nothing changed, but: %q", blip.desk.calls)
	}
	blip.message(0, win.WM_TIMER, pulseTimer, 0)
	if got := blip.desk.done(); !slices.Equal(got, []string{"change 1"}) {
		t.Errorf("a blink: %q, want only the picture changed", got)
	}
}

// Without a screen reader no icon is ever hidden. When one starts, the next
// refresh puts the names right, though the sessions are the same.
func TestScreenReaderStarts(t *testing.T) {
	blip := newTestTray(t)
	blip.show(nil)
	blip.desk.done()
	blip.show(sessions(1))
	if got := blip.desk.done(); !slices.Equal(got, []string{"change 1", "start timer"}) {
		t.Errorf("without one: %q", got)
	}
	blip.desk.reader = true
	blip.show(sessions(1))
	if got := blip.desk.done(); !slices.Equal(got, []string{"hide 1", "show 1"}) || blip.desk.names[1] != "s0: Thinking" {
		t.Errorf("%q, name %q", got, blip.desk.names[1])
	}
}

// Renaming an icon takes the keyboard focus off it, so that waits until the user
// has left the taskbar. The dot changes at once.
func TestRenameWaitsForTaskbar(t *testing.T) {
	blip := newTestTray(t)
	blip.desk.reader = true
	blip.show(nil)
	blip.desk.done()
	blip.desk.onBar = true
	blip.show(sessions(1))
	if got := blip.desk.done(); !slices.Equal(got, []string{"change 1", "start timer"}) {
		t.Errorf("on the taskbar: %q", got)
	}
	if got, want := blip.desk.icons[1].HIcon, blip.picture(art.Working, false); got != want {
		t.Errorf("on the taskbar: picture %#x, want %#x", got, want)
	}
	blip.desk.onBar = false
	if blip.show(sessions(1)); blip.desk.names[1] != "s0: Thinking" {
		t.Errorf("after leaving it: name %q", blip.desk.names[1])
	}
}

// An icon that can't be hidden still gets its new dot, and one that can't be
// shown again is tried at each refresh, whatever has the focus.
func TestRenameFails(t *testing.T) {
	blip := newTestTray(t)
	blip.desk.reader = true
	blip.show(nil)

	blip.desk.noHide = true
	blip.show(sessions(1))
	if got, want := blip.desk.icons[1].HIcon, blip.picture(art.Working, false); got != want {
		t.Errorf("can't hide: picture %#x, want %#x", got, want)
	}
	blip.desk.noHide = false
	if blip.show(sessions(1)); blip.desk.names[1] != "s0: Thinking" {
		t.Errorf("can hide again: name %q", blip.desk.names[1])
	}

	blip.desk.noShow = true
	blip.show(nil)
	if name, shown := blip.desk.names[1]; shown {
		t.Fatalf("shown as %q, though that fails", name)
	}
	blip.desk.noShow, blip.desk.reader, blip.desk.onBar = false, false, true
	if blip.show(nil); blip.desk.names[1] != "No sessions open: Sleeping" {
		t.Errorf("can show again: name %q", blip.desk.names[1])
	}
}

// An icon that was in the tray already has a name Blip doesn't know.
func TestRenameAlreadyThere(t *testing.T) {
	blip := newTestTray(t)
	blip.desk.reader = true
	blip.taskbarCreated = 0xC123
	blip.show(nil)
	blip.entries = sessions(1)
	blip.message(0, blip.taskbarCreated, 0, 0)
	if blip.show(sessions(1)); blip.desk.names[1] != "s0: Thinking" {
		t.Errorf("name %q", blip.desk.names[1])
	}
}

func TestRefresh(t *testing.T) {
	blip := newTestTray(t)
	for _, tt := range []struct {
		sessions   int
		perSession bool
		want       []string // each icon's hover text, by ID, on one line
	}{
		{0, true, []string{"No sessions open: Sleeping"}},
		{1, true, []string{"s0: Thinking"}},
		{3, true, []string{"s0: Thinking", "s1: Thinking", "s2: Thinking"}},
		{5, true, []string{"s0: Thinking", "s1: Thinking", "s2: Thinking", "s3: Thinking", "s4: Thinking"}},
		{7, true, []string{"s0: Thinking", "s1: Thinking", "s2: Thinking", "s3: Thinking", "s4: Thinking, s5: Thinking, s6: Thinking"}},
		{3, false, []string{"s0: Thinking, s1: Thinking, s2: Thinking"}},
		{0, false, []string{"No sessions open: Sleeping"}},
		{2, true, []string{"s0: Thinking", "s1: Thinking"}},
	} {
		blip.perSession = tt.perSession
		blip.show(sessions(tt.sessions))
		var got []string
		for id := range uint32(maxIcons) {
			if tip := blip.desk.tip(id + 1); tip != "" {
				got = append(got, strings.ReplaceAll(tip, "\n", ", "))
			}
		}
		if !slices.Equal(got, tt.want) || len(blip.desk.icons) != len(tt.want) {
			t.Errorf("%d sessions, an icon for each %v: %q, want %q", tt.sessions, tt.perSession, got, tt.want)
		}
	}
	blip.desk.done()
	if blip.show(sessions(2)); len(blip.desk.calls) != 0 {
		t.Errorf("nothing changed, but: %q", blip.desk.calls)
	}
}

// Explorer's new taskbar gets every icon again.
func TestExplorerRestarts(t *testing.T) {
	blip := newTestTray(t)
	blip.taskbarCreated = 0xC123
	blip.show(sessions(2))
	clear(blip.desk.icons)
	blip.message(0, blip.taskbarCreated, 0, 0)
	if len(blip.desk.icons) != 2 || blip.desk.tip(2) != "s1: Thinking" {
		t.Errorf("%d icons, the second %q", len(blip.desk.icons), blip.desk.tip(2))
	}
}

// The icons are made again for a light taskbar, and sent at once.
func TestTaskbarTurnsLight(t *testing.T) {
	blip := newTestTray(t)
	blip.show(sessions(1))
	blip.prefs.lightBar = true
	blip.message(0, win.WM_SETTINGCHANGE, 0, 0)
	if got, want := blip.desk.icons[1].HIcon, blip.picture(art.Working, false); got != want || !blip.lightBar {
		t.Errorf("light %v, picture %#x, want %#x", blip.lightBar, got, want)
	}
}

func TestPulse(t *testing.T) {
	blip := newTestTray(t)
	done, working := sessions(1), sessions(1)
	done[0].State = session.Done
	timer := func() []string { // what happened to the timer
		return slices.DeleteFunc(blip.desk.done(), func(call string) bool { return !strings.HasSuffix(call, "timer") })
	}
	for i, tt := range []struct {
		entries []overview.Entry
		want    []string
	}{
		{done, nil}, {working, []string{"start timer"}}, {working, nil}, {done, []string{"stop timer"}}, {nil, nil},
		{working, []string{"start timer"}},
	} {
		blip.show(tt.entries)
		if got := timer(); !slices.Equal(got, tt.want) {
			t.Errorf("step %d: %q, want %q", i, got, tt.want)
		}
	}

	tick := func() { blip.message(0, win.WM_TIMER, pulseTimer, 0) }
	for i, dim := range []bool{true, false, true} {
		if tick(); blip.desk.icons[1].HIcon != blip.picture(art.Working, dim) {
			t.Errorf("tick %d: the wrong picture, want dim %v", i+1, dim)
		}
	}

	// It stopped on the dim frame. The next blink starts on the bright one.
	blip.show(done)
	blip.show(working)
	if blip.desk.icons[1].HIcon != blip.picture(art.Working, false) {
		t.Error("the next blink starts dim")
	}
}

// Only the dots that blink are sent again at each tick.
func TestPulseLeavesOthersAlone(t *testing.T) {
	blip := newTestTray(t)
	entries := sessions(3)
	entries[0].State = session.Done
	blip.show(entries)
	blip.desk.done()
	blip.message(0, win.WM_TIMER, pulseTimer, 0)
	if got := blip.desk.done(); !slices.Equal(got, []string{"change 2", "change 3"}) {
		t.Errorf("%q, want only icons 2 and 3 changed", got)
	}
}

func TestLeftClick(t *testing.T) {
	for _, tt := range []struct {
		name     string
		sessions int
		icon     int
		opened   []string
		list     int // sessions in the list that opens, or 0
		menu     bool
	}{
		{"one session", 3, 2, []string{"s1"}, 0, false},
		{"several sessions", 7, 5, nil, 3, false},
		{"asleep", 0, 1, nil, 0, true},
		{"an icon that's gone", 1, 3, nil, 0, false},
		{"no such icon", 1, 9, nil, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			blip := newTestWindow(t)
			blip.show(sessions(tt.sessions))
			blip.event(tt.icon, win.NIN_SELECT)
			if !slices.Equal(*blip.opened, tt.opened) {
				t.Errorf("opened %q, want %q", *blip.opened, tt.opened)
			}
			l := &blip.list
			if l.open != (tt.list > 0 || tt.menu) || l.menu != tt.menu || l.focused != l.open {
				t.Errorf("list open %v, menu %v, with the focus %v", l.open, l.menu, l.focused)
			}
			if tt.list > 0 && (len(l.rows) != tt.list || l.rows[0].id != "s4") {
				t.Errorf("the list has %+v, want %d sessions from s4", l.rows, tt.list)
			}
		})
	}
}

// If Windows won't give the list the focus, it closes as one opened by hovering.
func TestLeftClickWithoutFocus(t *testing.T) {
	blip := newTestWindow(t)
	blip.desk.refuse = true
	blip.show(sessions(7))
	blip.event(5, win.NIN_SELECT)
	if l := &blip.list; !l.open || l.focused {
		t.Fatalf("open %v, focused %v", l.open, l.focused)
	}
	blip.list.away = time.Now().Add(-hoverGrace)
	if blip.list.checkMouse(); blip.list.open {
		t.Error("the list stayed open")
	}
}

// Without the list's window, a plain Windows menu does its job.
func TestWindowsMenu(t *testing.T) {
	closing := fmt.Sprintf("post %#x", win.WM_CLOSE)
	for _, tt := range []struct {
		name   string
		event  uint32
		pick   int
		items  int // sessions, a line and Exit
		opened []string
		closes bool
	}{
		{"left-click", win.NIN_SELECT, menuSession + 1, 3 + 2, []string{"s5"}, false},
		{"right-click", win.WM_CONTEXTMENU, menuSession + 1, 7 + 2, []string{"s1"}, false},
		{"nothing chosen", win.WM_CONTEXTMENU, 0, 7 + 2, nil, false},
		{"Exit", win.WM_CONTEXTMENU, menuExit, 7 + 2, nil, true},
	} {
		blip := newTestTray(t)
		blip.show(sessions(7))
		blip.desk.pick = tt.pick
		blip.event(5, tt.event)
		if len(blip.desk.menu) != tt.items {
			t.Errorf("%s: %d items, want %d: %+v", tt.name, len(blip.desk.menu), tt.items, blip.desk.menu)
		}
		if !slices.Equal(*blip.opened, tt.opened) {
			t.Errorf("%s: opened %q, want %q", tt.name, *blip.opened, tt.opened)
		}
		if closes := slices.Contains(blip.desk.calls, closing); closes != tt.closes {
			t.Errorf("%s: closes Blip %v, want %v", tt.name, closes, tt.closes)
		}
	}
}

// clickControl clicks one of the controls of the menu's row of a kind, from 1, or
// the row itself if part is 0.
func (blip testTray) clickControl(t *testing.T, k rowKind, part int) {
	t.Helper()
	x := 20
	if part > 0 {
		s := blip.list.controls(k, blip.list.listWidth())[part-1]
		x = s.x + s.w/2
	}
	blip.list.stuck = 0 // the real mouse doesn't move away from − or +
	where := blip.at(x, blip.rowOf(t, k), 5)
	blip.send(win.WM_LBUTTONDOWN, 0, where)
	blip.send(win.WM_LBUTTONUP, 0, where)
}

// openedMenu is the right-click menu, open for three sessions.
func openedMenu(t *testing.T) testTray {
	t.Helper()
	blip := newTestWindow(t)
	blip.show(sessions(3))
	if blip.event(1, win.WM_CONTEXTMENU); !blip.list.open || !blip.list.menu {
		t.Fatal("a right-click didn't open the menu")
	}
	return blip
}

// Clicking a setting saves it, applies it and shows it, and the menu stays open.
func TestMenuSettings(t *testing.T) {
	blip := openedMenu(t)
	row := func(k rowKind) listRow { return blip.list.rows[blip.rowOf(t, k)] }

	blip.clickControl(t, perSessionRow, 0)
	if blip.prefs.perSession || row(perSessionRow).on || len(blip.desk.icons) != 1 {
		t.Errorf("one icon: saved %v, shown %v, %d icons", blip.prefs.perSession, row(perSessionRow).on, len(blip.desk.icons))
	}
	blip.clickControl(t, perSessionRow, 0)
	if !blip.prefs.perSession || !row(perSessionRow).on || len(blip.desk.icons) != 3 {
		t.Errorf("an icon for each: saved %v, shown %v, %d icons", blip.prefs.perSession, row(perSessionRow).on, len(blip.desk.icons))
	}

	if blip.clickControl(t, startupRow, 0); !blip.prefs.startup || !row(startupRow).on {
		t.Errorf("Start with Windows: saved %v, shown %v", blip.prefs.startup, row(startupRow).on)
	}

	for i, c := range prefs.Colors {
		was := blip.prefs.blink[c]
		blip.clickControl(t, blinkRow, i+1)
		if blip.prefs.blink[c] == was || blip.blink[c] == was || row(blinkRow).blink[i] == was {
			t.Errorf("blinking dot %d was %v: saved %v, used %v, shown %v", i+1, was, blip.prefs.blink[c], blip.blink[c], row(blinkRow).blink[i])
		}
	}
	if blip.pulsing {
		t.Error("the timer runs though the sessions' yellow no longer blinks")
	}

	width := blip.list.listWidth()
	blip.clickControl(t, zoomRow, zoomIn)
	if blip.prefs.zoom != 125 || row(zoomRow).zoom.now != 125 || blip.list.listWidth() <= width {
		t.Errorf("zoom: saved %d%%, shown %d%%, width from %d to %d", blip.prefs.zoom, row(zoomRow).zoom.now, width, blip.list.listWidth())
	}
	if !blip.list.open {
		t.Error("the menu closed")
	}

	blip.desk.done()
	blip.clickControl(t, exitRow, 0)
	if got, want := blip.desk.done(), fmt.Sprintf("post %#x", win.WM_CLOSE); blip.list.open || !slices.Contains(got, want) {
		t.Errorf("Exit: menu open %v, %q, want %q", blip.list.open, got, want)
	}
}

// A setting that can't be saved stays as it was, in the menu too.
func TestMenuSettingsNotSaved(t *testing.T) {
	blip := openedMenu(t)
	blip.prefs.broken = true
	before := slices.Clone(blip.list.rows)
	blip.clickControl(t, perSessionRow, 0)
	blip.clickControl(t, startupRow, 0)
	blip.clickControl(t, blinkRow, 1)
	blip.clickControl(t, zoomRow, zoomIn)
	for i, r := range blip.list.rows {
		if r.part = before[i].part; r != before[i] {
			t.Errorf("row %d is %+v, was %+v", i, r, before[i])
		}
	}
	if len(blip.desk.icons) != 3 || !blip.pulsing {
		t.Errorf("%d icons, blinking %v", len(blip.desk.icons), blip.pulsing)
	}
}
