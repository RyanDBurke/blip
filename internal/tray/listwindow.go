package tray

import (
	"errors"
	"image/color"
	"time"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/art"
	"github.com/RyanDBurke/blip/internal/logfile"
	"github.com/RyanDBurke/blip/internal/overview"
	"github.com/RyanDBurke/blip/internal/setup"
	"github.com/RyanDBurke/blip/internal/win"
)

// The session list's window (list.go has the logic). It shows while the mouse
// is over an icon, and after a click on one that stands for several sessions.
// Blip draws it: a row per session, with its dot, its title and, on the right,
// its status in the dot's color. The rows are a standard list box, so that
// screen readers can read them.
//
// Opened by hovering, it never takes the focus. Opened with a click or the
// keyboard, it does, and closes when it loses it.

const (
	listClass = "BlipListWindow"

	hoverTimer = 1                      // timer ID, in the list's window
	hoverMs    = 100                    // how often to check where the mouse is
	hoverGrace = 300 * time.Millisecond // how long the mouse may be away from a list it opened

	// reclick is how soon after a click on an icon has closed its list that
	// click arrives; it mustn't open the list again.
	reclick = 500 * time.Millisecond

	// Sizes at 100% scaling.
	listGap     = 8  // between the list and the taskbar
	listTop     = 4  // above and below the rows
	listPad     = 16 // left of the dots and right of the statuses
	listDotGap  = 10 // between a dot and its title
	listColGap  = 20 // between the titles and the widest status
	listRowMin  = 32 // a row's height, unless the dot or text needs more
	listRowPad  = 8  // the least a row is higher than its dot and text
	listMarkPad = 4  // between the highlight and the list's sides
	listRound   = 5  // the radius of the highlight's corners
)

// Issue #55: shared package state, wired straight to the registry and Windows

// list is the session list. Like state, only the tray's own thread touches it.
var list struct {
	hwnd    windows.HWND // 0 if it couldn't be made
	box     win.ListBox
	boxProc uintptr // the list box's own window procedure

	open    bool
	focused bool // opened with a click or the keyboard, so it has the focus
	byMouse bool // opened by hovering with the mouse
	slot    int  // the icon it's for
	icon    windows.Rect
	rect    windows.Rect

	rows    []listRow
	more    int              // sessions there's no row for
	all     []overview.Entry // the latest details of every session
	mouse   win.POINT        // where the mouse was last
	pressed bool             // the mouse button went down in the list
	away    time.Time        // when the mouse left; zero while it's here

	light bool
	font  windows.Handle
	dots  map[art.State]windows.Handle
	mark  []byte // the highlight, as pixels

	rowHeight, textHeight, titleWidth int

	lostSlot int       // the icon of the last list that closed by losing the focus
	lostAt   time.Time // when it did
}

var errNoList = errors.New("the list has no window")

// makeList creates the list's window, hidden. If it fails, the icons use
// Windows' plain hover text and a menu instead.
func makeList(inst windows.Handle) {
	class := windows.StringToUTF16Ptr(listClass)
	wc := win.WNDCLASSEXW{WndProc: windows.NewCallback(listProc), Instance: inst, ClassName: class}
	hwnd, err := func() (windows.HWND, error) {
		if _, err := win.RegisterClassEx(&wc); err != nil {
			return 0, err
		}
		hwnd, err := win.CreateListWindow(class, inst)
		if err != nil {
			return 0, err
		}
		if list.box, err = win.CreateListBox(hwnd, inst); err == nil {
			list.boxProc, err = win.Subclass(windows.HWND(list.box), windows.NewCallback(boxProc))
		}
		if err != nil {
			win.DestroyWindow(hwnd)
			return 0, err
		}
		return hwnd, nil
	}()
	if err != nil {
		logfile.Printf("session list: %v", err)
	}
	list.hwnd = hwnd
}

// tipFlags says which hover text the icons use: Blip's list, or Windows' own.
func tipFlags() uint32 {
	if list.hwnd != 0 {
		return win.NIF_TIP
	}
	return win.NIF_TIP | win.NIF_SHOWTIP
}

// hoverList opens icon i's list because the mouse rests on the icon, or the
// keyboard has reached it. It leaves alone a list the user is busy with.
func hoverList(i int) {
	if list.hwnd == 0 || list.open && (list.focused || mouseIn(list.rect)) {
		return
	}
	if err := openList(i, false); err != nil {
		logfile.Printf("session list: %v", err)
	}
}

// openList shows icon i's list, with the focus if it was clicked or chosen
// with the keyboard. If it's open already, it only gets the focus: its rows
// stay where they are.
func openList(i int, focus bool) error {
	if list.hwnd == 0 {
		return errNoList
	}
	if i < 0 || i >= len(state.slots) || !state.slots[i].added {
		return nil // the icon was just removed
	}
	if !list.open || list.slot != i {
		closeList()
		icon, err := win.NotifyIconRect(state.hwnd, uint32(i+1))
		if err != nil {
			return err
		}
		work, err := win.WorkArea(icon)
		if err != nil {
			return err
		}
		list.slot = i
		if err := showList(icon, work, state.slots[i].view.Entries); err != nil {
			closeList()
			return err
		}
	}
	if focus && !list.focused {
		focusList()
	}
	return nil
}

// showList fills the list with entries and shows it by the icon, without the
// focus.
func showList(icon, work windows.Rect, entries []overview.Entry) error {
	font, err := win.ListFont()
	if err != nil {
		return err
	}
	// From here on, closeList has something to free.
	list.open, list.focused, list.font = true, false, font
	list.dots = map[art.State]windows.Handle{}
	list.light = setup.LightApps()
	list.icon, list.all = icon, entries
	list.byMouse, list.pressed, list.away = mouseIn(icon), false, time.Time{}
	list.mouse, _ = win.GetCursorPos()

	w, h := layoutList(work, entries)
	pal := colors(list.light)
	list.mark = roundedBox(w-2*scaled(listMarkPad), list.rowHeight, scaled(listRound), pal.mark, pal.back)
	texts := make([]string, len(list.rows))
	for i, r := range list.rows {
		texts[i] = r.text()
	}
	if err := list.box.SetRows(texts, list.rowHeight); err != nil {
		return err
	}
	name := "Sessions"
	if list.more > 0 { // "+N more" is only drawn, so screen readers get it here
		name += ", " + overview.More(list.more)
	}
	win.SetWindowText(list.hwnd, name)
	win.SetWindowText(windows.HWND(list.box), name)

	x, y := placeList(icon, work, w, h, scaled(listGap))
	list.rect = windows.Rect{Left: int32(x), Top: int32(y), Right: int32(x + w), Bottom: int32(y + h)}
	list.box.Move(0, scaled(listTop), w, len(list.rows)*list.rowHeight)
	if err := win.ShowAt(list.hwnd, x, y, w, h); err != nil {
		return err
	}
	if list.byMouse {
		win.SetTimer(list.hwnd, hoverTimer, hoverMs)
	}
	return nil
}

// layoutList makes the rows that fit and works out the sizes of everything,
// returning the window's. They hold for as long as the list is open, so there's
// room for the widest status, whatever they are now.
func layoutList(work windows.Rect, entries []overview.Entry) (w, h int) {
	dot := win.SmallIconSize()
	rows, _ := newRows(entries, maxSessions)
	list.titleWidth, list.textHeight = 0, 0
	statusWidth := 0
	win.Measure(list.hwnd, list.font, func(c win.Canvas) {
		for _, r := range rows {
			tw, _ := c.TextSize(r.title)
			list.titleWidth = max(list.titleWidth, tw)
		}
		for _, s := range overview.Statuses() {
			sw, sh := c.TextSize(s)
			statusWidth, list.textHeight = max(statusWidth, sw), max(list.textHeight, sh)
		}
	})
	rest := titleX() + scaled(listColGap) + statusWidth + scaled(listPad)
	room := int(work.Right-work.Left) - 2*scaled(listGap)
	list.titleWidth = max(0, min(list.titleWidth, room-rest)) // a longer title ends in "…"
	list.rowHeight = max(scaled(listRowMin), max(dot, list.textHeight)+scaled(listRowPad))

	extra := 2 * scaled(listTop)
	fit := rowsThatFit(len(entries), listSpace(list.icon, work, scaled(listGap)), list.rowHeight, extra)
	list.rows, list.more = newRows(entries, fit)
	h = extra + len(list.rows)*list.rowHeight
	if list.more > 0 {
		h += list.rowHeight
	}
	return rest + list.titleWidth, h
}

// focusList gives an open list the focus, so that the keyboard works in it and
// a click elsewhere closes it. If Windows refuses, nothing would say when to
// close it, so it goes on as if opened by hovering.
func focusList() {
	win.SetForegroundWindow(list.hwnd)
	if windows.GetForegroundWindow() != list.hwnd {
		list.byMouse = true
		win.SetTimer(list.hwnd, hoverTimer, hoverMs)
		return
	}
	list.focused = true
	win.KillTimer(list.hwnd, hoverTimer)
	win.SetFocus(windows.HWND(list.box))
	if list.box.Chosen() < 0 {
		list.box.Choose(0)
	}
}

// refreshList brings an open list's rows up to date. all is every session.
func refreshList(all []overview.Entry) {
	if !list.open {
		return
	}
	// A list opened by hovering goes with its icon. One that says there are no
	// sessions is wrong once there are, and has nothing to click.
	if !list.focused && !state.slots[list.slot].added || list.rows[0].id == "" && len(all) > 0 {
		closeList()
		return
	}
	if icon, err := win.NotifyIconRect(state.hwnd, uint32(list.slot+1)); err == nil {
		list.icon = icon // it may have moved along the taskbar
	}
	setListRows(all)
}

// setListRows shows the sessions' current details in the rows.
func setListRows(all []overview.Entry) {
	list.all = all
	old := list.rows
	list.rows = updateRows(old, all)
	for i, r := range list.rows {
		if r == old[i] {
			continue
		}
		if err := list.box.SetRow(i, r.text()); err != nil {
			logfile.Printf("session list: %v", err)
			closeList()
			return
		}
	}
}

// closeList hides the list and frees what it drew with.
func closeList() {
	if !list.open {
		return
	}
	list.open, list.focused = false, false // first: hiding it sends messages here
	win.KillTimer(list.hwnd, hoverTimer)
	win.ShowWindow(list.hwnd, windows.SW_HIDE)
	win.DeleteObject(list.font)
	for _, h := range list.dots {
		win.DestroyIcon(h)
	}
	list.dots, list.mark = nil, nil
}

// closedByClick reports whether this click on icon i is the one that has just
// closed its list, by taking the focus from it.
func closedByClick(i int) bool {
	yes := i == list.lostSlot && time.Since(list.lostAt) < reclick
	list.lostAt = time.Time{}
	return yes
}

// openRow closes the list and opens row i's session, unless it can't be.
func openRow(i int) {
	if i < 0 || i >= len(list.rows) || list.rows[i].gray {
		return
	}
	id := list.rows[i].id
	for _, e := range list.all {
		if e.ID == id {
			// The click or key press was ours, which lets us take the
			// foreground. We need it before we can hand it to another window.
			win.SetForegroundWindow(state.hwnd)
			closeList()
			list.lostAt = time.Time{}
			focusSession(e)
			return
		}
	}
}

// checkMouse closes a list opened by hovering once the mouse has been away
// from it and its icon for a moment.
func checkMouse() {
	if !list.open || list.focused || !list.byMouse {
		return
	}
	p, err := win.GetCursorPos()
	switch {
	case err == nil && keepOpen(p, list.icon, list.rect):
		list.away = time.Time{}
	case list.away.IsZero():
		list.away = time.Now()
	case time.Since(list.away) >= hoverGrace:
		closeList()
	}
}

// mouseIn reports whether the mouse is over r.
func mouseIn(r windows.Rect) bool {
	p, err := win.GetCursorPos()
	return err == nil && contains(r, p)
}

// scaled is a size at 100% scaling in real pixels.
func scaled(n int) int {
	return n * win.SystemDPI() / 96
}

// listDot is the icon for a state, made the first time it's needed: the dot
// the taskbar shows, in its bright frame, as the list's don't blink.
func listDot(s art.State) windows.Handle {
	h, ok := list.dots[s]
	if !ok {
		var err error
		if h, err = art.Icon(art.Dot(s, false, list.light, win.SmallIconSize())); err != nil {
			logfile.Printf("session list, dot for %s: %v", s, err)
		}
		list.dots[s] = h
	}
	return h
}

// listWidth is how wide the open list is.
func listWidth() int {
	return int(list.rect.Right - list.rect.Left)
}

// titleX is where the titles start.
func titleX() int {
	return scaled(listPad) + win.SmallIconSize() + scaled(listDotGap)
}

// moreWidth is the room for "+N more". It has no status beside it, so that's
// the rest of the row: the titles may all be shorter than it is.
func moreWidth() int {
	return listWidth() - titleX() - scaled(listPad)
}

// drawStatus writes a status at the right of a row that starts at top.
func drawStatus(c win.Canvas, top int, status string, col color.NRGBA) {
	w, _ := c.TextSize(status)
	c.Text(listWidth()-scaled(listPad)-w, textTop(top), w, status, col)
}

// textTop is where the text goes in a row that starts at top.
func textTop(top int) int {
	return top + (list.rowHeight-list.textHeight)/2
}

// paintList draws everything but the rows.
func paintList(c win.Canvas) {
	pal := colors(list.light)
	c.Fill(0, 0, listWidth(), int(list.rect.Bottom-list.rect.Top), pal.back)
	if list.more > 0 {
		c.Text(titleX(), textTop(scaled(listTop)+len(list.rows)*list.rowHeight), moreWidth(), overview.More(list.more), pal.gray)
	}
}

// drawRow draws row i, which starts at top in the list box.
func drawRow(c win.Canvas, i, top int, chosen bool) {
	if i >= len(list.rows) {
		return
	}
	pal, r, width := colors(list.light), list.rows[i], listWidth()
	c.Fill(0, top, width, list.rowHeight, pal.back)
	if chosen {
		c.Picture(scaled(listMarkPad), top, width-2*scaled(listMarkPad), list.rowHeight, list.mark)
	}
	dot := win.SmallIconSize()
	c.Icon(scaled(listPad), top+(list.rowHeight-dot)/2, dot, listDot(r.state))
	col := pal.text
	if r.gray {
		col = pal.gray
	}
	c.Text(titleX(), textTop(top), list.titleWidth, r.title, col)
	drawStatus(c, top, r.status, pal.status(r))
}

// listProc handles the list window's messages.
func listProc(hwnd windows.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	if state.crashed { // see wndProc
		return win.DefWindowProc(hwnd, msg, wParam, lParam)
	}
	switch msg {
	case win.WM_PAINT:
		if list.open {
			win.Paint(hwnd, list.font, paintList)
			return 0
		}
	case win.WM_DRAWITEM:
		if list.open {
			win.DrawRow(lParam, list.font, drawRow)
		}
		return 1
	case win.WM_ERASEBKGND:
		return 1 // paintList covers everything; erasing first would flicker
	case win.WM_MOUSEACTIVATE:
		return win.MA_NOACTIVATE // clicking a row mustn't take the focus first
	case win.WM_ACTIVATE:
		if wParam&0xFFFF == win.WA_INACTIVE {
			if list.open && list.focused {
				list.lostSlot, list.lostAt = list.slot, time.Now()
				closeList()
			}
			return 0
		}
	case win.WM_TIMER:
		if wParam == hoverTimer {
			checkMouse()
		}
		return 0
	case win.WM_CLOSE: // Alt+F4: the window is used again
		closeList()
		return 0
	}
	return win.DefWindowProc(hwnd, msg, wParam, lParam)
}

// boxProc gets the list box's messages first. The list box would take the
// focus at a click, so the mouse is handled here, and so are Enter and Esc.
func boxProc(hwnd windows.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	if !state.crashed && list.open {
		switch msg {
		case win.WM_ERASEBKGND:
			return 1 // the rows cover it
		case win.WM_MOUSEMOVE:
			// Windows also sends this when the mouse hasn't moved, e.g. as the
			// list opens under it. That mustn't undo a choice made with the keys.
			if p, err := win.GetCursorPos(); err == nil && p != list.mouse {
				list.mouse = p
				if i := list.box.RowAt(lParam); i != list.box.Chosen() {
					list.box.Choose(i)
				}
			}
			win.NotifyMouseLeave(hwnd)
			return 0
		case win.WM_MOUSELEAVE:
			if !list.focused {
				list.box.Choose(-1)
			}
			return 0
		case win.WM_LBUTTONDOWN, win.WM_LBUTTONDBLCLK:
			list.pressed = true
			return 0
		case win.WM_LBUTTONUP:
			if list.pressed {
				list.pressed = false
				openRow(list.box.RowAt(lParam))
			}
			return 0
		case win.WM_KEYDOWN:
			switch wParam {
			case win.VK_RETURN:
				// Not if it's held down: it may be the press that opened the list.
				if lParam&win.KF_REPEAT == 0 {
					openRow(list.box.Chosen())
				}
				return 0
			case win.VK_ESCAPE:
				closeList()
				return 0
			}
		}
	}
	return win.CallWindowProc(list.boxProc, hwnd, msg, wParam, lParam)
}
