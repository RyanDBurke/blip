package tray

import (
	"fmt"
	"image/color"
	"slices"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/art"
	"github.com/RyanDBurke/blip/internal/overview"
	"github.com/RyanDBurke/blip/internal/session"
	"github.com/RyanDBurke/blip/internal/win"
)

// sessions is n sessions that can be opened, s0, s1 and so on, all thinking.
func sessions(n int) []overview.Entry {
	var entries []overview.Entry
	for i := range n {
		id := fmt.Sprintf("s%d", i)
		entries = append(entries, overview.Entry{ID: id, Title: id, State: session.Working, ClaudePID: 1})
	}
	return entries
}

func TestNewRows(t *testing.T) {
	for _, tt := range []struct{ sessions, limit, rows, more int }{
		{1, 15, 1, 0}, {15, 15, 15, 0}, {16, 15, 15, 1}, {40, 15, 15, 25}, {5, 3, 3, 2},
	} {
		rows, more := newRows(sessions(tt.sessions), tt.limit)
		if len(rows) != tt.rows || more != tt.more || rows[0].id != "s0" {
			t.Errorf("%d sessions, at most %d: %d rows from %q and %d more, want %d from s0 and %d",
				tt.sessions, tt.limit, len(rows), rows[0].id, more, tt.rows, tt.more)
		}
	}
	rows, more := newRows(nil, 15)
	want := []listRow{{title: "No sessions open", status: "Sleeping", state: art.Sleeping, gray: true}}
	if !slices.Equal(rows, want) || more != 0 {
		t.Errorf("no sessions: %+v and %d more, want %+v", rows, more, want)
	}
}

func TestRowText(t *testing.T) {
	e := overview.Entry{ID: "a", Title: "R&D", State: session.Needs, ClaudePID: 1}
	if got, want := rowFor(e).text(), "R&D, Needs your input"; got != want {
		t.Errorf("text %q, want %q", got, want)
	}
	e.ClaudePID = 0
	if got, want := rowFor(e).text(), "R&D, Needs your input, can't be opened"; got != want {
		t.Errorf("grayed: text %q, want %q", got, want)
	}
	rows, _ := newRows(nil, 15)
	if got, want := rows[0].text(), "No sessions open, Sleeping"; got != want {
		t.Errorf("no sessions: text %q, want %q", got, want)
	}
}

func TestCanOpen(t *testing.T) {
	for _, tt := range []struct {
		name string
		e    overview.Entry
		want bool
	}{
		{"in a terminal", overview.Entry{ClaudePID: 1}, true},
		{"in the desktop app", overview.Entry{ClaudePID: 1, AppSession: "local_1"}, true},
		{"in the desktop app, in WSL", overview.Entry{AppSession: "local_1"}, true},
		{"nothing known", overview.Entry{}, false},
	} {
		if got := canOpen(tt.e); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
		if got := rowFor(tt.e).gray; got == tt.want {
			t.Errorf("%s: gray is %v", tt.name, got)
		}
	}
}

// While a list is open its rows keep their sessions and places, whatever
// happens to the sessions.
func TestUpdateRows(t *testing.T) {
	entries := sessions(3)
	rows, _ := newRows(entries, 15)

	now := sessions(4) // s3 is new
	now[2].State = session.Needs
	now[0].Title = "renamed"
	now = slices.Delete(now, 1, 2) // s1 has closed
	overview.Sort(now)             // s2 is now the most urgent

	want := []listRow{
		{id: "s0", title: "renamed", status: "Thinking", state: art.Working},
		{id: "s1", title: "s1", status: "Closed", state: art.Sleeping, gray: true},
		{id: "s2", title: "s2", status: "Needs your input", state: art.Needs},
	}
	got := updateRows(rows, now)
	if !slices.Equal(got, want) {
		t.Errorf("rows %+v, want %+v", got, want)
	}
	if rows[0].title != "s0" {
		t.Error("the old rows changed too")
	}
	if got = updateRows(got, entries); got[1].status != "Thinking" || got[1].gray {
		t.Errorf("s1 came back as %+v", got[1])
	}

	none, _ := newRows(nil, 15)
	if got := updateRows(none, entries); !slices.Equal(got, none) {
		t.Errorf("the row for no sessions became %+v", got)
	}
}

func TestRowsThatFit(t *testing.T) {
	const rowHeight, extra = 24, 36
	for _, tt := range []struct{ sessions, space, want int }{
		{0, 1000, 1},
		{1, 1000, 1},
		{15, 1000, 15},
		{16, 1000, 15},
		{40, 1000, 15},
		{15, extra + 15*rowHeight, 15},     // just fits
		{15, extra + 15*rowHeight - 1, 13}, // 14 lines: 13 sessions and "+2 more"
		{16, extra + 15*rowHeight, 14},     // 15 lines: 14 sessions and "+2 more"
		{5, 10, 1},                         // hopeless, but never none
	} {
		if got := rowsThatFit(tt.sessions, tt.space, rowHeight, extra); got != tt.want {
			t.Errorf("%d sessions in %d px: %d rows, want %d", tt.sessions, tt.space, got, tt.want)
		}
	}
}

// All 15 sessions fit a 1080p screen at 150% scaling, where the taskbar is 72 px.
func TestListFits1080p(t *testing.T) {
	at150 := func(n int) int { return n * 3 / 2 }
	icon, work := rect(1000, 1020, 1036, 1068), rect(0, 0, 1920, 1008)
	space := listSpace(icon, work, at150(listGap))
	if got := rowsThatFit(maxSessions, space, at150(listRowMin), 2*at150(listTop)); got != maxSessions {
		t.Errorf("%d rows, want %d", got, maxSessions)
	}
}

func TestListColorsReadable(t *testing.T) {
	for _, light := range []bool{false, true} {
		pal := colors(light)
		for where, back := range map[string]color.NRGBA{"a row": pal.back, "a highlighted row": pal.mark} {
			if got := contrast(pal.control, back); got < 3 { // enough for shapes
				t.Errorf("light %v: a control on %s has a contrast of %.2f, want at least 3", light, where, got)
			}
		}
		for name, col := range map[string]color.NRGBA{
			"text": pal.text, "gray": pal.gray, "red": pal.red, "yellow": pal.yellow, "green": pal.green,
		} {
			for where, back := range map[string]color.NRGBA{"a row": pal.back, "a highlighted row": pal.mark} {
				if got := contrast(col, back); got < 4.5 {
					t.Errorf("light %v: %s on %s has a contrast of %.2f, want at least 4.5", light, name, where, got)
				}
			}
		}
	}
}

func TestStatusColor(t *testing.T) {
	pal := colors(false)
	for _, tt := range []struct {
		state session.State
		want  color.NRGBA
	}{
		{session.Needs, pal.red}, {session.Failed, pal.red}, {session.Working, pal.yellow},
		{session.Done, pal.green}, {session.Stopped, pal.green}, {session.Ready, pal.gray},
	} {
		e := overview.Entry{ID: "a", State: tt.state, ClaudePID: 1}
		if got := pal.status(rowFor(e)); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.state, got, tt.want)
		}
		e.ClaudePID = 0
		if got := pal.status(rowFor(e)); got != pal.gray {
			t.Errorf("%s, can't be opened: %v, want gray", tt.state, got)
		}
	}
}

func TestRoundedBox(t *testing.T) {
	pal := colors(false)
	for _, percent := range []int{100, 125, 150, 200, 500} {
		w, h, r := 200*percent/100, listRowMin*percent/100, listRound*percent/100
		pix := roundedBox(w, h, r, pal.mark, pal.back)
		if len(pix) != w*h*4 {
			t.Fatalf("%d%%: %d bytes for %d×%d", percent, len(pix), w, h)
		}
		at := func(x, y int) color.NRGBA {
			p := pix[(y*w+x)*4:]
			return color.NRGBA{R: p[2], G: p[1], B: p[0], A: p[3]}
		}
		if at(0, 0) != pal.back {
			t.Errorf("%d%%: the corner is %v, want the background", percent, at(0, 0))
		}
		if at(w/2, h/2) != pal.mark || at(w/2, 0) != pal.mark || at(0, h/2) != pal.mark {
			t.Errorf("%d%%: the middle or a side isn't all the highlight's color", percent)
		}
		smooth := false
		for y := range h {
			for x := range w {
				c := at(x, y)
				smooth = smooth || c != pal.back && c != pal.mark
				if c != at(w-1-x, y) || c != at(x, h-1-y) {
					t.Fatalf("%d%%: not the same on every side at %d,%d", percent, x, y)
				}
			}
		}
		if !smooth {
			t.Errorf("%d%%: the corners are jagged", percent)
		}
	}
}

// A box with an edge has three colors: the background's at the corners, the
// edge's along the sides and its own in the middle.
func TestOutlinedBox(t *testing.T) {
	pal := colors(false)
	for _, line := range []int{1, 2, 5} {
		w, h := 28*line, 24*line
		pix := outlinedBox(w, h, 5*line, line, pal.hot, pal.control, pal.back)
		at := func(x, y int) color.NRGBA {
			p := pix[(y*w+x)*4:]
			return color.NRGBA{R: p[2], G: p[1], B: p[0], A: p[3]}
		}
		if at(0, 0) != pal.back || at(w-1, h-1) != pal.back {
			t.Errorf("%d px edge: the corner is %v, want the background", line, at(0, 0))
		}
		if at(w/2, 0) != pal.control || at(w/2, line-1) != pal.control || at(0, h/2) != pal.control {
			t.Errorf("%d px edge: a side isn't the edge's color", line)
		}
		if at(w/2, line) != pal.hot || at(w/2, h/2) != pal.hot {
			t.Errorf("%d px edge: the inside isn't the box's color", line)
		}
	}
}

// rect is a Rect from its edges.
func rect(left, top, right, bottom int32) windows.Rect {
	return windows.Rect{Left: left, Top: top, Right: right, Bottom: bottom}
}

var (
	bottomBar = rect(0, 0, 1920, 1032)
	topBar    = rect(0, 48, 1920, 1080)
	leftBar   = rect(48, 0, 1920, 1080)
	rightBar  = rect(0, 0, 1872, 1080)
	secondBar = rect(-1920, 0, 0, 1032) // a screen to the left of the main one
)

func TestPlaceList(t *testing.T) {
	tests := []struct {
		name       string
		icon, work windows.Rect
		x, y       int
	}{
		{"over the icon", rect(1000, 1040, 1024, 1072), bottomBar, 912, 924},
		{"kept on screen", rect(1890, 1040, 1914, 1072), bottomBar, 1712, 924},
		{"in the ^ overflow", rect(1000, 900, 1024, 924), bottomBar, 912, 792},
		{"under a top taskbar", rect(1000, 8, 1024, 40), topBar, 912, 56},
		{"beside a left taskbar", rect(8, 500, 40, 524), leftBar, 56, 462},
		{"low on a left taskbar", rect(8, 1050, 40, 1074), leftBar, 56, 980},
		{"beside a right taskbar", rect(1880, 500, 1912, 524), rightBar, 1664, 462},
		{"high on a right taskbar", rect(1880, 4, 1912, 28), rightBar, 1664, 0},
		{"on a second screen", rect(-900, 1040, -876, 1072), secondBar, -988, 924},
	}
	for _, tt := range tests {
		if x, y := placeList(tt.icon, tt.work, 200, 100, 8); x != tt.x || y != tt.y {
			t.Errorf("%s: at %d,%d, want %d,%d", tt.name, x, y, tt.x, tt.y)
		}
	}
}

// However many sessions there are, wherever the icon is and whatever the
// scaling, the list is all on the screen and clear of its icon, and the mouse
// can go straight from one to the other.
func TestListFitsScreen(t *testing.T) {
	const gap = 8
	for _, tt := range []struct {
		name       string
		icon, work windows.Rect
	}{
		{"bottom", rect(1700, 1040, 1724, 1072), bottomBar},
		{"overflow", rect(1700, 900, 1724, 924), bottomBar},
		{"overflow, high up", rect(1700, 300, 1724, 324), bottomBar},
		{"top", rect(1700, 8, 1724, 40), topBar},
		{"left", rect(8, 900, 40, 924), leftBar},
		{"right", rect(1880, 60, 1912, 84), rightBar},
		{"second screen", rect(-100, 1040, -76, 1072), secondBar},
	} {
		for _, rowHeight := range []int{32, 64, 96, 160} { // 100% to 500%
			for _, n := range []int{1, 9, 15, 40} {
				extra := rowHeight / 4 // above and below the rows
				fit := rowsThatFit(n, listSpace(tt.icon, tt.work, gap), rowHeight, extra)
				h := extra + fit*rowHeight
				if fit < n {
					h += rowHeight
				}
				x, y := placeList(tt.icon, tt.work, 600, h, gap)
				list := rect(int32(x), int32(y), int32(x+600), int32(y+h))
				where := fmt.Sprintf("%s, %d sessions, %d px rows", tt.name, n, rowHeight)
				if list.Left < tt.work.Left || list.Top < tt.work.Top || list.Right > tt.work.Right || list.Bottom > tt.work.Bottom {
					t.Errorf("%s: %+v isn't all on the screen", where, list)
				}
				if list.Left < tt.icon.Right && tt.icon.Left < list.Right && list.Top < tt.icon.Bottom && tt.icon.Top < list.Bottom {
					t.Errorf("%s: %+v covers the icon", where, list)
				}
				// Straight out of the icon, toward the list. (A slanted way may
				// cross the next icon; the list's delay in closing covers that.)
				from := win.POINT{X: (tt.icon.Left + tt.icon.Right) / 2, Y: (tt.icon.Top + tt.icon.Bottom) / 2}
				to := win.POINT{X: from.X, Y: (list.Top + list.Bottom) / 2}
				if besideTaskbar(tt.icon, tt.work) {
					to = win.POINT{X: (list.Left + list.Right) / 2, Y: from.Y}
				}
				if !contains(list, to) {
					t.Errorf("%s: %+v isn't in line with the icon", where, list)
				}
				for i := range int32(101) {
					p := win.POINT{X: from.X + (to.X-from.X)*i/100, Y: from.Y + (to.Y-from.Y)*i/100}
					if !keepOpen(p, tt.icon, list) {
						t.Errorf("%s: closes at %+v on the way to the list", where, p)
						break
					}
				}
			}
		}
	}
}

func TestKeepOpen(t *testing.T) {
	icon, list := rect(1000, 1040, 1024, 1072), rect(900, 900, 1100, 1032)
	side, beside := rect(8, 500, 40, 524), rect(56, 400, 256, 600)
	for _, tt := range []struct {
		name       string
		mouse      win.POINT
		icon, list windows.Rect
		want       bool
	}{
		{"on the icon", win.POINT{X: 1010, Y: 1050}, icon, list, true},
		{"on the list", win.POINT{X: 910, Y: 905}, icon, list, true},
		{"between them", win.POINT{X: 1010, Y: 1035}, icon, list, true},
		{"between them, off to the side", win.POINT{X: 905, Y: 1035}, icon, list, true},
		{"on the next icon", win.POINT{X: 1030, Y: 1050}, icon, list, false},
		{"above the list", win.POINT{X: 1000, Y: 899}, icon, list, false},
		{"beside the list", win.POINT{X: 1100, Y: 950}, icon, list, false},
		{"between them, left taskbar", win.POINT{X: 48, Y: 510}, side, beside, true},
		{"next icon, left taskbar", win.POINT{X: 20, Y: 530}, side, beside, false},
	} {
		if got := keepOpen(tt.mouse, tt.icon, tt.list); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

// A switch that's on has the accent color, if that shows up on every row.
func TestSwitchOn(t *testing.T) {
	blue, paleBlue := color.NRGBA{0x00, 0x67, 0xC0, 0xFF}, color.NRGBA{0x4C, 0xC2, 0xFF, 0xFF}
	for _, tt := range []struct {
		light        bool
		accent, want color.NRGBA
	}{
		{false, paleBlue, paleBlue},
		{true, blue, blue},
		{false, blue, colors(false).text},
		{true, paleBlue, colors(true).text},
	} {
		if got := colors(tt.light).switchOn(tt.accent); got != tt.want {
			t.Errorf("light %v, accent %v: %v, want %v", tt.light, tt.accent, got, tt.want)
		}
	}
}
