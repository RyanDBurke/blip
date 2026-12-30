package tray

import (
	"errors"
	"image/color"
	"slices"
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
// The right-click menu is the same window, with every session and a row for each
// of Blip's settings below them (menu.go).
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
	listLine    = 9  // a line between groups of rows, with the space around it

	// The menu's controls.
	switchWidth   = 32
	switchHeight  = 16
	switchKnob    = 8
	chipWidth     = 28 // a dot to click
	buttonWidth   = 26 // − or +
	zoomTextWidth = 42 // between them
	controlHeight = 24
	controlGap    = 4
)

// Issue #54: shared package state, wired straight to the registry and Windows

// list is the session list. Like the Tray, only its own thread touches it.
var list struct {
	hwnd    windows.HWND // 0 if it couldn't be made
	box     win.ListBox
	boxProc uintptr // the list box's own window procedure

	open    bool
	menu    bool // it's the right-click menu
	focused bool // opened with a click or the keyboard, so it has the focus
	byMouse bool // opened by hovering with the mouse
	slot    int  // the icon it's for
	icon    windows.Rect
	work    windows.Rect // its screen, less the taskbar
	rect    windows.Rect

	rows    []listRow
	all     []overview.Entry // the latest details of every session
	mouse   win.POINT        // where the mouse was last
	pressed bool             // the mouse button went down in the list
	away    time.Time        // when the mouse left; zero while it's here

	screen int // the display scaling: 96 is 100%
	zoom   zooming
	dpi    int // the scaling it's drawn at: both together
	light  bool
	on     color.NRGBA // switches that are on
	font   windows.Handle
	dots   map[art.State]windows.Handle
	mark   []byte // the highlight, as pixels

	rowHeight, textHeight, titleWidth int

	// stuck is the button of the Zoom row that was just clicked. The menu moves
	// as it changes size, so until the mouse leaves the place it was clicked at,
	// it still counts as on that button: another quick click mustn't hit
	// something else.
	stuck   int
	stuckAt win.POINT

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
// keyboard has reached it. It leaves alone the menu, and a list the user is busy
// with.
func (t *Tray) hoverList(i int) {
	if list.hwnd == 0 || list.open && (list.menu || list.focused || mouseIn(list.rect)) {
		return
	}
	if err := t.openList(i, false, false); err != nil {
		logfile.Printf("session list: %v", err)
	}
}

// openList shows icon i's list, or the menu, with the focus if it was clicked or
// chosen with the keyboard. If it's open already, it only gets the focus: its
// rows stay where they are.
func (t *Tray) openList(i int, menu, focus bool) error {
	if list.hwnd == 0 {
		return errNoList
	}
	if i < 0 || i >= len(t.slots) || !t.slots[i].added {
		return nil // the icon was just removed
	}
	if !list.open || list.slot != i || list.menu != menu {
		closeList()
		icon, err := win.NotifyIconRect(t.hwnd, uint32(i+1))
		if err != nil {
			return err
		}
		work, err := win.WorkArea(icon)
		if err != nil {
			return err
		}
		entries := t.slots[i].view.Entries
		if menu {
			entries = t.src.Entries()
		}
		list.slot = i
		if err := t.showList(icon, work, entries, menu); err != nil {
			closeList()
			return err
		}
	}
	if focus && !list.focused {
		focusList()
	}
	return nil
}

// showList fills the list with entries, and the settings if it's the menu, and
// shows it by the icon, without the focus.
func (t *Tray) showList(icon, work windows.Rect, entries []overview.Entry, menu bool) error {
	list.open, list.menu, list.focused = true, menu, false
	list.icon, list.work, list.all = icon, work, entries
	list.byMouse, list.pressed, list.away = mouseIn(icon), false, time.Time{}
	list.mouse, _ = win.GetCursorPos()
	list.stuck = 0
	list.light = setup.LightApps()
	list.on = colors(list.light).switchOn(setup.Accent(list.light))
	list.screen = t.screenDPI()
	if err := t.fitList(); err != nil {
		return err
	}
	if list.byMouse {
		win.SetTimer(list.hwnd, hoverTimer, hoverMs)
	}
	return nil
}

// fitList draws the open list at the zoom the user picked, or the biggest that
// fits the screen, with a row for each session there's room for.
func (t *Tray) fitList() error {
	gap := listMargin()
	list.zoom = chooseZoom(t.zoom, list.screen,
		int(list.work.Right-list.work.Left)-2*gap, listSpace(list.icon, list.work, gap))
	list.dpi = list.screen * list.zoom.now / 100
	freeDrawing()
	font, err := win.ListFont(list.dpi)
	if err != nil {
		return err
	}
	list.font, list.dots = font, map[art.State]windows.Handle{}

	w, h := t.layoutList(list.work, list.all)
	pal := colors(list.light)
	list.mark = roundedBox(w-2*scaled(listMarkPad), list.rowHeight, scaled(listRound), pal.mark, pal.back)
	rows := make([]win.Row, len(list.rows))
	for i, r := range list.rows {
		rows[i] = r.boxRow()
	}
	if err := list.box.SetRows(rows); err != nil {
		return err
	}
	name := "Sessions"
	if list.menu {
		name = "Blip"
	}
	win.SetWindowText(list.hwnd, name)
	win.SetWindowText(windows.HWND(list.box), name)

	x, y := placeList(list.icon, list.work, w, h, gap)
	list.rect = windows.Rect{Left: int32(x), Top: int32(y), Right: int32(x + w), Bottom: int32(y + h)}
	list.box.Move(0, scaled(listTop), w, h-2*scaled(listTop))
	list.box.Redraw() // moving it doesn't
	return win.ShowAt(list.hwnd, x, y, w, h)
}

// listMargin is the space between the list and the taskbar. It doesn't zoom, so
// the edge of the menu by the taskbar stays put.
func listMargin() int {
	return atDPI(listGap, list.screen)
}

// layoutList makes the rows that fit and works out the sizes of everything,
// returning the window's. They hold for as long as the list is open, so there's
// room for the widest status, whatever they are now.
func (t *Tray) layoutList(work windows.Rect, entries []overview.Entry) (w, h int) {
	dot := win.SmallIconSize(list.dpi)
	rows, _ := newRows(entries, maxSessions)
	var below []listRow // the sessions
	if list.menu {
		below = settingRows(t.currentSettings())
	}
	list.titleWidth, list.textHeight = 0, 0
	statusWidth, settingsWidth := 0, 0
	win.Measure(list.hwnd, list.font, func(c win.Canvas) {
		for _, r := range rows {
			tw, _ := c.TextSize(r.title)
			list.titleWidth = max(list.titleWidth, tw)
		}
		for _, s := range overview.Statuses() {
			sw, sh := c.TextSize(s)
			statusWidth, list.textHeight = max(statusWidth, sw), max(list.textHeight, sh)
		}
		for _, r := range below {
			settingsWidth = max(settingsWidth, settingWidth(c, r))
		}
	})
	rest := titleX() + scaled(listColGap) + statusWidth + scaled(listPad)
	room := int(work.Right-work.Left) - 2*listMargin()
	list.titleWidth = max(list.titleWidth, settingsWidth-rest)
	list.titleWidth = max(0, min(list.titleWidth, room-rest)) // a longer title ends in "…"
	list.rowHeight = max(scaled(listRowMin), max(dot, list.textHeight)+scaled(listRowPad))

	extra := 2 * scaled(listTop)
	for _, r := range below {
		extra += r.height()
	}
	fit := rowsThatFit(len(entries), listSpace(list.icon, work, listMargin()), list.rowHeight, extra)
	rows, more := newRows(entries, fit)
	if more > 0 {
		rows = append(rows, listRow{kind: moreRow, title: overview.More(more), gray: true})
	}
	h = extra + len(rows)*list.rowHeight
	list.rows = append(rows, below...)
	return rest + list.titleWidth, h
}

// height is how high a row is, with the line above it if it has one.
func (r listRow) height() int {
	if r.line {
		return list.rowHeight + scaled(listLine)
	}
	return list.rowHeight
}

// boxRow is the row as the list box has it.
func (r listRow) boxRow() win.Row {
	return win.Row{Text: r.text(), Height: r.height()}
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
func (t *Tray) refreshList(all []overview.Entry) {
	if !list.open {
		return
	}
	// A list opened by hovering goes with its icon. One that says there are no
	// sessions is wrong once there are, and has nothing to click, unless it's
	// the menu: that mustn't go while the user is changing settings.
	if !list.focused && !t.slots[list.slot].added || !list.menu && list.rows[0].id == "" && len(all) > 0 {
		closeList()
		return
	}
	if icon, err := win.NotifyIconRect(t.hwnd, uint32(list.slot+1)); err == nil {
		list.icon = icon // it may have moved along the taskbar
	}
	setListRows(all)
}

// setListRows shows the sessions' current details in the rows.
func setListRows(all []overview.Entry) {
	list.all = all
	changeRows(updateRows(list.rows, all))
}

// changeRows shows rows in place of the ones there, as many, drawing only those
// that differ.
func changeRows(rows []listRow) {
	old := list.rows
	list.rows = rows
	for i, r := range rows {
		if r == old[i] {
			continue
		}
		if r.text() == old[i].text() {
			list.box.Redraw() // nothing new for screen readers
			continue
		}
		if err := list.box.SetRow(i, r.boxRow()); err != nil {
			logfile.Printf("session list: %v", err)
			closeList()
			return
		}
	}
}

// highlight highlights row i, or none if it's -1, and one of its controls, or
// none if part is 0.
func highlight(i, part int) {
	if i != list.box.Chosen() {
		list.box.Choose(i)
	}
	rows := slices.Clone(list.rows)
	for j := range rows {
		rows[j].part = 0
	}
	if i >= 0 {
		rows[i].part = part
	}
	changeRows(rows)
}

// rowAt is the row at a point given as a mouse message's lParam, and which of
// its controls. It's -1 on the line above a row: a click there does nothing.
func rowAt(lParam uintptr) (i, part int) {
	x, y := int(int16(lParam)), int(int16(lParam>>16))
	if x < 0 || x >= listWidth() {
		return -1, 0
	}
	bottom := 0
	for i, r := range list.rows {
		bottom += r.height()
		if y < bottom {
			if y < bottom-list.rowHeight || y < 0 {
				return -1, 0
			}
			return i, controlAt(r.kind, x, listWidth())
		}
	}
	return -1, 0
}

// keyboardMoved highlights the first dot of Blinking dots once the keyboard has
// moved to that row from row before, as Left and Right go from dot to dot.
func keyboardMoved(before int) {
	i := list.box.Chosen()
	if i < 0 || i == before {
		return
	}
	part := 0
	if list.rows[i].kind == blinkRow {
		part = 1
	}
	highlight(i, part)
}

// moveAcross answers Left (-1) and Right (1): on Blinking dots they go from dot
// to dot, and on Zoom they change it.
func (t *Tray) moveAcross(by int) {
	i := list.box.Chosen()
	if i < 0 {
		return
	}
	switch r := list.rows[i]; r.kind {
	case blinkRow:
		highlight(i, max(1, min(len(setup.Colors), r.part+by)))
	case zoomRow:
		highlight(i, 0)
		t.changeZoom(by)
	}
}

// mouseTarget is rowAt, except that it stays on a button of the Zoom row that
// was just clicked (see list.stuck).
func mouseTarget(lParam uintptr) (i, part int) {
	if list.stuck == 0 {
		return rowAt(lParam)
	}
	p, err := win.GetCursorPos()
	near := int32(atDPI(stuckNear, list.screen))
	if err != nil || max(p.X-list.stuckAt.X, list.stuckAt.X-p.X) > near || max(p.Y-list.stuckAt.Y, list.stuckAt.Y-p.Y) > near {
		list.stuck = 0
		return rowAt(lParam)
	}
	return slices.IndexFunc(list.rows, func(r listRow) bool { return r.kind == zoomRow }), list.stuck
}

// closeList hides the list and frees what it drew with.
func closeList() {
	if !list.open {
		return
	}
	list.open, list.focused = false, false // first: hiding it sends messages here
	win.KillTimer(list.hwnd, hoverTimer)
	win.ShowWindow(list.hwnd, windows.SW_HIDE)
	freeDrawing()
	list.menu = false
}

// freeDrawing frees what the list is drawn with.
func freeDrawing() {
	if list.font != 0 {
		win.DeleteObject(list.font)
	}
	for _, h := range list.dots {
		win.DestroyIcon(h)
	}
	list.font, list.dots, list.mark = 0, nil, nil
}

// closedByClick reports whether this click on icon i is the one that has just
// closed its list, by taking the focus from it.
func closedByClick(i int) bool {
	yes := i == list.lostSlot && time.Since(list.lostAt) < reclick
	list.lostAt = time.Time{}
	return yes
}

// openRow closes the list and opens row i's session, unless it can't be.
func (t *Tray) openRow(i int) {
	if i < 0 || i >= len(list.rows) || list.rows[i].gray {
		return
	}
	id := list.rows[i].id
	for _, e := range list.all {
		if e.ID == id {
			// The click or key press was ours, which lets us take the
			// foreground. We need it before we can hand it to another window.
			win.SetForegroundWindow(t.hwnd)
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
	return atDPI(n, list.dpi)
}

// listDot is the icon for a state, made the first time it's needed: the dot
// the taskbar shows, in its bright frame, as the list's don't blink.
func listDot(s art.State) windows.Handle {
	h, ok := list.dots[s]
	if !ok {
		var err error
		if h, err = art.Icon(art.Dot(s, false, list.light, win.SmallIconSize(list.dpi))); err != nil {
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
	return scaled(listPad) + win.SmallIconSize(list.dpi) + scaled(listDotGap)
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

// paintList draws the space around the rows.
func paintList(c win.Canvas) {
	c.Fill(0, 0, listWidth(), int(list.rect.Bottom-list.rect.Top), colors(list.light).back)
}

// drawRow draws row i, which starts at top in the list box.
func drawRow(c win.Canvas, i, top int, chosen bool) {
	if i >= len(list.rows) {
		return
	}
	pal, r, width := colors(list.light), list.rows[i], listWidth()
	c.Fill(0, top, width, r.height(), pal.back)
	if r.line {
		c.Fill(scaled(listPad), top+scaled(listLine)/2, width-2*scaled(listPad), max(1, scaled(1)), pal.line)
		top += scaled(listLine)
	}
	back := pal.back
	if chosen {
		c.Picture(scaled(listMarkPad), top, width-2*scaled(listMarkPad), list.rowHeight, list.mark)
		back = pal.mark
	}
	switch r.kind {
	case sessionRow:
	case moreRow:
		c.Text(titleX(), textTop(top), moreWidth(), r.title, pal.gray)
		return
	default:
		drawSetting(c, r, top, back)
		return
	}
	dot := win.SmallIconSize(list.dpi)
	c.Icon(scaled(listPad), top+(list.rowHeight-dot)/2, dot, listDot(r.state))
	col := pal.text
	if r.gray {
		col = pal.gray
	}
	c.Text(titleX(), textTop(top), list.titleWidth, r.title, col)
	drawStatus(c, top, r.status, pal.status(r))
}

// listProc gets the list window's messages.
func listProc(hwnd windows.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	if current == nil {
		return win.DefWindowProc(hwnd, msg, wParam, lParam)
	}
	return current.listMessage(hwnd, msg, wParam, lParam)
}

// listMessage handles a message sent to the list window.
func (t *Tray) listMessage(hwnd windows.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	if t.crashed { // see message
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

// boxProc gets the list box's messages first.
func boxProc(hwnd windows.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	if current == nil {
		return win.CallWindowProc(list.boxProc, hwnd, msg, wParam, lParam)
	}
	return current.boxMessage(hwnd, msg, wParam, lParam)
}

// boxMessage handles a message sent to the list box. The list box would take the
// focus at a click, so the mouse is handled here, and so are most of the keys.
func (t *Tray) boxMessage(hwnd windows.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	if !t.crashed && list.open {
		switch msg {
		case win.WM_ERASEBKGND:
			return 1 // the rows cover it
		case win.WM_MOUSEMOVE:
			// Windows also sends this when the mouse hasn't moved, e.g. as the
			// list opens under it. That mustn't undo a choice made with the keys.
			if p, err := win.GetCursorPos(); err == nil && p != list.mouse {
				list.mouse = p
				highlight(mouseTarget(lParam))
			}
			win.NotifyMouseLeave(hwnd)
			return 0
		case win.WM_MOUSELEAVE:
			if !list.focused {
				highlight(-1, 0)
			}
			return 0
		case win.WM_LBUTTONDOWN, win.WM_LBUTTONDBLCLK:
			list.pressed = true
			return 0
		case win.WM_LBUTTONUP:
			if list.pressed {
				list.pressed = false
				i, part := mouseTarget(lParam)
				highlight(i, part)
				if i >= 0 && list.rows[i].kind == zoomRow && part != list.stuck {
					list.stuck = part
					list.stuckAt, _ = win.GetCursorPos()
				}
				t.activate(i)
			}
			return 0
		case win.WM_KEYDOWN:
			switch wParam {
			case win.VK_RETURN, win.VK_SPACE:
				// Not if it's held down: it may be the press that opened the list.
				if lParam&win.KF_REPEAT == 0 {
					t.activate(list.box.Chosen())
				}
				return 0
			case win.VK_LEFT:
				t.moveAcross(-1)
				return 0
			case win.VK_RIGHT:
				t.moveAcross(1)
				return 0
			case win.VK_ESCAPE:
				closeList()
				return 0
			}
			before := list.box.Chosen()
			r := win.CallWindowProc(list.boxProc, hwnd, msg, wParam, lParam) // e.g. Up and Down
			keyboardMoved(before)
			return r
		}
	}
	return win.CallWindowProc(list.boxProc, hwnd, msg, wParam, lParam)
}
