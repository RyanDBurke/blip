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

// sessionList is the session list, or the menu. Like the Tray it's part of, only
// the Tray's own thread touches it.
type sessionList struct {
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
func (l *sessionList) makeList(inst windows.Handle) {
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
		if l.box, err = win.CreateListBox(hwnd, inst); err == nil {
			l.boxProc, err = win.Subclass(windows.HWND(l.box), windows.NewCallback(boxProc))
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
	l.hwnd = hwnd
}

// tipFlags says which hover text the icons use: Blip's list, or Windows' own.
func (l *sessionList) tipFlags() uint32 {
	if l.hwnd != 0 {
		return win.NIF_TIP
	}
	return win.NIF_TIP | win.NIF_SHOWTIP
}

// hoverList opens icon i's list because the mouse rests on the icon, or the
// keyboard has reached it. It leaves alone the menu, and a list the user is busy
// with.
func (t *Tray) hoverList(i int) {
	l := &t.list
	if l.hwnd == 0 || l.open && (l.menu || l.focused || mouseIn(l.rect)) {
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
	l := &t.list
	if l.hwnd == 0 {
		return errNoList
	}
	if i < 0 || i >= len(t.slots) || !t.slots[i].added {
		return nil // the icon was just removed
	}
	if !l.open || l.slot != i || l.menu != menu {
		l.closeList()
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
		l.slot = i
		if err := t.showList(icon, work, entries, menu); err != nil {
			l.closeList()
			return err
		}
	}
	if focus && !l.focused {
		l.focusList()
	}
	return nil
}

// showList fills the list with entries, and the settings if it's the menu, and
// shows it by the icon, without the focus.
func (t *Tray) showList(icon, work windows.Rect, entries []overview.Entry, menu bool) error {
	l := &t.list
	l.open, l.menu, l.focused = true, menu, false
	l.icon, l.work, l.all = icon, work, entries
	l.byMouse, l.pressed, l.away = mouseIn(icon), false, time.Time{}
	l.mouse, _ = win.GetCursorPos()
	l.stuck = 0
	l.light = setup.LightApps()
	l.on = colors(l.light).switchOn(setup.Accent(l.light))
	l.screen = t.screenDPI()
	if err := t.fitList(); err != nil {
		return err
	}
	if l.byMouse {
		win.SetTimer(l.hwnd, hoverTimer, hoverMs)
	}
	return nil
}

// fitList draws the open list at the zoom the user picked, or the biggest that
// fits the screen, with a row for each session there's room for.
func (t *Tray) fitList() error {
	l := &t.list
	gap := l.listMargin()
	l.zoom = chooseZoom(t.zoom, l.screen,
		int(l.work.Right-l.work.Left)-2*gap, listSpace(l.icon, l.work, gap))
	l.dpi = l.screen * l.zoom.now / 100
	l.freeDrawing()
	font, err := win.ListFont(l.dpi)
	if err != nil {
		return err
	}
	l.font, l.dots = font, map[art.State]windows.Handle{}

	w, h := t.layoutList(l.work, l.all)
	pal := colors(l.light)
	l.mark = roundedBox(w-2*l.scaled(listMarkPad), l.rowHeight, l.scaled(listRound), pal.mark, pal.back)
	rows := make([]win.Row, len(l.rows))
	for i, r := range l.rows {
		rows[i] = l.boxRow(r)
	}
	if err := l.box.SetRows(rows); err != nil {
		return err
	}
	name := "Sessions"
	if l.menu {
		name = "Blip"
	}
	win.SetWindowText(l.hwnd, name)
	win.SetWindowText(windows.HWND(l.box), name)

	x, y := placeList(l.icon, l.work, w, h, gap)
	l.rect = windows.Rect{Left: int32(x), Top: int32(y), Right: int32(x + w), Bottom: int32(y + h)}
	l.box.Move(0, l.scaled(listTop), w, h-2*l.scaled(listTop))
	l.box.Redraw() // moving it doesn't
	return win.ShowAt(l.hwnd, x, y, w, h)
}

// listMargin is the space between the list and the taskbar. It doesn't zoom, so
// the edge of the menu by the taskbar stays put.
func (l *sessionList) listMargin() int {
	return atDPI(listGap, l.screen)
}

// layoutList makes the rows that fit and works out the sizes of everything,
// returning the window's. They hold for as long as the list is open, so there's
// room for the widest status, whatever they are now.
func (t *Tray) layoutList(work windows.Rect, entries []overview.Entry) (w, h int) {
	l := &t.list
	dot := win.SmallIconSize(l.dpi)
	rows, _ := newRows(entries, maxSessions)
	var below []listRow // the sessions
	if l.menu {
		below = settingRows(t.currentSettings())
	}
	l.titleWidth, l.textHeight = 0, 0
	statusWidth, settingsWidth := 0, 0
	win.Measure(l.hwnd, l.font, func(c win.Canvas) {
		for _, r := range rows {
			tw, _ := c.TextSize(r.title)
			l.titleWidth = max(l.titleWidth, tw)
		}
		for _, s := range overview.Statuses() {
			sw, sh := c.TextSize(s)
			statusWidth, l.textHeight = max(statusWidth, sw), max(l.textHeight, sh)
		}
		for _, r := range below {
			settingsWidth = max(settingsWidth, l.settingWidth(c, r))
		}
	})
	rest := l.titleX() + l.scaled(listColGap) + statusWidth + l.scaled(listPad)
	room := int(work.Right-work.Left) - 2*l.listMargin()
	l.titleWidth = max(l.titleWidth, settingsWidth-rest)
	l.titleWidth = max(0, min(l.titleWidth, room-rest)) // a longer title ends in "…"
	l.rowHeight = max(l.scaled(listRowMin), max(dot, l.textHeight)+l.scaled(listRowPad))

	extra := 2 * l.scaled(listTop)
	for _, r := range below {
		extra += l.height(r)
	}
	fit := rowsThatFit(len(entries), listSpace(l.icon, work, l.listMargin()), l.rowHeight, extra)
	rows, more := newRows(entries, fit)
	if more > 0 {
		rows = append(rows, listRow{kind: moreRow, title: overview.More(more), gray: true})
	}
	h = extra + len(rows)*l.rowHeight
	l.rows = append(rows, below...)
	return rest + l.titleWidth, h
}

// height is how high a row is, with the line above it if it has one.
func (l *sessionList) height(r listRow) int {
	if r.line {
		return l.rowHeight + l.scaled(listLine)
	}
	return l.rowHeight
}

// boxRow is the row as the list box has it.
func (l *sessionList) boxRow(r listRow) win.Row {
	return win.Row{Text: r.text(), Height: l.height(r)}
}

// focusList gives an open list the focus, so that the keyboard works in it and
// a click elsewhere closes it. If Windows refuses, nothing would say when to
// close it, so it goes on as if opened by hovering.
func (l *sessionList) focusList() {
	win.SetForegroundWindow(l.hwnd)
	if windows.GetForegroundWindow() != l.hwnd {
		l.byMouse = true
		win.SetTimer(l.hwnd, hoverTimer, hoverMs)
		return
	}
	l.focused = true
	win.KillTimer(l.hwnd, hoverTimer)
	win.SetFocus(windows.HWND(l.box))
	if l.box.Chosen() < 0 {
		l.box.Choose(0)
	}
}

// refreshList brings an open list's rows up to date. all is every session.
func (t *Tray) refreshList(all []overview.Entry) {
	l := &t.list
	if !l.open {
		return
	}
	// A list opened by hovering goes with its icon. One that says there are no
	// sessions is wrong once there are, and has nothing to click, unless it's
	// the menu: that mustn't go while the user is changing settings.
	if !l.focused && !t.slots[l.slot].added || !l.menu && l.rows[0].id == "" && len(all) > 0 {
		l.closeList()
		return
	}
	if icon, err := win.NotifyIconRect(t.hwnd, uint32(l.slot+1)); err == nil {
		l.icon = icon // it may have moved along the taskbar
	}
	l.setListRows(all)
}

// setListRows shows the sessions' current details in the rows.
func (l *sessionList) setListRows(all []overview.Entry) {
	l.all = all
	l.changeRows(updateRows(l.rows, all))
}

// changeRows shows rows in place of the ones there, as many, drawing only those
// that differ.
func (l *sessionList) changeRows(rows []listRow) {
	old := l.rows
	l.rows = rows
	for i, r := range rows {
		if r == old[i] {
			continue
		}
		if r.text() == old[i].text() {
			l.box.Redraw() // nothing new for screen readers
			continue
		}
		if err := l.box.SetRow(i, l.boxRow(r)); err != nil {
			logfile.Printf("session list: %v", err)
			l.closeList()
			return
		}
	}
}

// highlight highlights row i, or none if it's -1, and one of its controls, or
// none if part is 0.
func (l *sessionList) highlight(i, part int) {
	if i != l.box.Chosen() {
		l.box.Choose(i)
	}
	rows := slices.Clone(l.rows)
	for j := range rows {
		rows[j].part = 0
	}
	if i >= 0 {
		rows[i].part = part
	}
	l.changeRows(rows)
}

// rowAt is the row at a point given as a mouse message's lParam, and which of
// its controls. It's -1 on the line above a row: a click there does nothing.
func (l *sessionList) rowAt(lParam uintptr) (i, part int) {
	x, y := int(int16(lParam)), int(int16(lParam>>16))
	if x < 0 || x >= l.listWidth() {
		return -1, 0
	}
	bottom := 0
	for i, r := range l.rows {
		bottom += l.height(r)
		if y < bottom {
			if y < bottom-l.rowHeight || y < 0 {
				return -1, 0
			}
			return i, l.controlAt(r.kind, x, l.listWidth())
		}
	}
	return -1, 0
}

// keyboardMoved highlights the first dot of Blinking dots once the keyboard has
// moved to that row from row before, as Left and Right go from dot to dot.
func (l *sessionList) keyboardMoved(before int) {
	i := l.box.Chosen()
	if i < 0 || i == before {
		return
	}
	part := 0
	if l.rows[i].kind == blinkRow {
		part = 1
	}
	l.highlight(i, part)
}

// moveAcross answers Left (-1) and Right (1): on Blinking dots they go from dot
// to dot, and on Zoom they change it.
func (t *Tray) moveAcross(by int) {
	l := &t.list
	i := l.box.Chosen()
	if i < 0 {
		return
	}
	switch r := l.rows[i]; r.kind {
	case blinkRow:
		l.highlight(i, max(1, min(len(setup.Colors), r.part+by)))
	case zoomRow:
		l.highlight(i, 0)
		t.changeZoom(by)
	}
}

// mouseTarget is rowAt, except that it stays on a button of the Zoom row that
// was just clicked (see sessionList.stuck).
func (l *sessionList) mouseTarget(lParam uintptr) (i, part int) {
	if l.stuck == 0 {
		return l.rowAt(lParam)
	}
	p, err := win.GetCursorPos()
	near := int32(atDPI(stuckNear, l.screen))
	if err != nil || max(p.X-l.stuckAt.X, l.stuckAt.X-p.X) > near || max(p.Y-l.stuckAt.Y, l.stuckAt.Y-p.Y) > near {
		l.stuck = 0
		return l.rowAt(lParam)
	}
	return slices.IndexFunc(l.rows, func(r listRow) bool { return r.kind == zoomRow }), l.stuck
}

// closeList hides the list and frees what it drew with.
func (l *sessionList) closeList() {
	if !l.open {
		return
	}
	l.open, l.focused = false, false // first: hiding it sends messages here
	win.KillTimer(l.hwnd, hoverTimer)
	win.ShowWindow(l.hwnd, windows.SW_HIDE)
	l.freeDrawing()
	l.menu = false
}

// freeDrawing frees what the list is drawn with.
func (l *sessionList) freeDrawing() {
	if l.font != 0 {
		win.DeleteObject(l.font)
	}
	for _, h := range l.dots {
		win.DestroyIcon(h)
	}
	l.font, l.dots, l.mark = 0, nil, nil
}

// closedByClick reports whether this click on icon i is the one that has just
// closed its list, by taking the focus from it.
func (l *sessionList) closedByClick(i int) bool {
	yes := i == l.lostSlot && time.Since(l.lostAt) < reclick
	l.lostAt = time.Time{}
	return yes
}

// openRow closes the list and opens row i's session, unless it can't be.
func (t *Tray) openRow(i int) {
	l := &t.list
	if i < 0 || i >= len(l.rows) || l.rows[i].gray {
		return
	}
	id := l.rows[i].id
	for _, e := range l.all {
		if e.ID == id {
			// The click or key press was ours, which lets us take the
			// foreground. We need it before we can hand it to another window.
			win.SetForegroundWindow(t.hwnd)
			l.closeList()
			l.lostAt = time.Time{}
			focusSession(e)
			return
		}
	}
}

// checkMouse closes a list opened by hovering once the mouse has been away
// from it and its icon for a moment.
func (l *sessionList) checkMouse() {
	if !l.open || l.focused || !l.byMouse {
		return
	}
	p, err := win.GetCursorPos()
	switch {
	case err == nil && keepOpen(p, l.icon, l.rect):
		l.away = time.Time{}
	case l.away.IsZero():
		l.away = time.Now()
	case time.Since(l.away) >= hoverGrace:
		l.closeList()
	}
}

// mouseIn reports whether the mouse is over r.
func mouseIn(r windows.Rect) bool {
	p, err := win.GetCursorPos()
	return err == nil && contains(r, p)
}

// scaled is a size at 100% scaling in real pixels.
func (l *sessionList) scaled(n int) int {
	return atDPI(n, l.dpi)
}

// listDot is the icon for a state, made the first time it's needed: the dot
// the taskbar shows, in its bright frame, as the list's don't blink.
func (l *sessionList) listDot(s art.State) windows.Handle {
	h, ok := l.dots[s]
	if !ok {
		var err error
		if h, err = art.Icon(art.Dot(s, false, l.light, win.SmallIconSize(l.dpi))); err != nil {
			logfile.Printf("session list, dot for %s: %v", s, err)
		}
		l.dots[s] = h
	}
	return h
}

// listWidth is how wide the open list is.
func (l *sessionList) listWidth() int {
	return int(l.rect.Right - l.rect.Left)
}

// titleX is where the titles start.
func (l *sessionList) titleX() int {
	return l.scaled(listPad) + win.SmallIconSize(l.dpi) + l.scaled(listDotGap)
}

// moreWidth is the room for "+N more". It has no status beside it, so that's
// the rest of the row: the titles may all be shorter than it is.
func (l *sessionList) moreWidth() int {
	return l.listWidth() - l.titleX() - l.scaled(listPad)
}

// drawStatus writes a status at the right of a row that starts at top.
func (l *sessionList) drawStatus(c win.Canvas, top int, status string, col color.NRGBA) {
	w, _ := c.TextSize(status)
	c.Text(l.listWidth()-l.scaled(listPad)-w, l.textTop(top), w, status, col)
}

// textTop is where the text goes in a row that starts at top.
func (l *sessionList) textTop(top int) int {
	return top + (l.rowHeight-l.textHeight)/2
}

// paintList draws the space around the rows.
func (l *sessionList) paintList(c win.Canvas) {
	c.Fill(0, 0, l.listWidth(), int(l.rect.Bottom-l.rect.Top), colors(l.light).back)
}

// drawRow draws row i, which starts at top in the list box.
func (l *sessionList) drawRow(c win.Canvas, i, top int, chosen bool) {
	if i >= len(l.rows) {
		return
	}
	pal, r, width := colors(l.light), l.rows[i], l.listWidth()
	c.Fill(0, top, width, l.height(r), pal.back)
	if r.line {
		c.Fill(l.scaled(listPad), top+l.scaled(listLine)/2, width-2*l.scaled(listPad), max(1, l.scaled(1)), pal.line)
		top += l.scaled(listLine)
	}
	back := pal.back
	if chosen {
		c.Picture(l.scaled(listMarkPad), top, width-2*l.scaled(listMarkPad), l.rowHeight, l.mark)
		back = pal.mark
	}
	switch r.kind {
	case sessionRow:
	case moreRow:
		c.Text(l.titleX(), l.textTop(top), l.moreWidth(), r.title, pal.gray)
		return
	default:
		l.drawSetting(c, r, top, back)
		return
	}
	dot := win.SmallIconSize(l.dpi)
	c.Icon(l.scaled(listPad), top+(l.rowHeight-dot)/2, dot, l.listDot(r.state))
	col := pal.text
	if r.gray {
		col = pal.gray
	}
	c.Text(l.titleX(), l.textTop(top), l.titleWidth, r.title, col)
	l.drawStatus(c, top, r.status, pal.status(r))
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
	l := &t.list
	if t.crashed { // see message
		return win.DefWindowProc(hwnd, msg, wParam, lParam)
	}
	switch msg {
	case win.WM_PAINT:
		if l.open {
			win.Paint(hwnd, l.font, l.paintList)
			return 0
		}
	case win.WM_DRAWITEM:
		if l.open {
			win.DrawRow(lParam, l.font, l.drawRow)
		}
		return 1
	case win.WM_ERASEBKGND:
		return 1 // paintList covers everything; erasing first would flicker
	case win.WM_MOUSEACTIVATE:
		return win.MA_NOACTIVATE // clicking a row mustn't take the focus first
	case win.WM_ACTIVATE:
		if wParam&0xFFFF == win.WA_INACTIVE {
			if l.open && l.focused {
				l.lostSlot, l.lostAt = l.slot, time.Now()
				l.closeList()
			}
			return 0
		}
	case win.WM_TIMER:
		if wParam == hoverTimer {
			l.checkMouse()
		}
		return 0
	case win.WM_CLOSE: // Alt+F4: the window is used again
		l.closeList()
		return 0
	}
	return win.DefWindowProc(hwnd, msg, wParam, lParam)
}

// boxProc gets the list box's messages first.
func boxProc(hwnd windows.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	if current == nil {
		return win.DefWindowProc(hwnd, msg, wParam, lParam)
	}
	return current.boxMessage(hwnd, msg, wParam, lParam)
}

// boxMessage handles a message sent to the list box. The list box would take the
// focus at a click, so the mouse is handled here, and so are most of the keys.
func (t *Tray) boxMessage(hwnd windows.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	l := &t.list
	if !t.crashed && l.open {
		switch msg {
		case win.WM_ERASEBKGND:
			return 1 // the rows cover it
		case win.WM_MOUSEMOVE:
			// Windows also sends this when the mouse hasn't moved, e.g. as the
			// list opens under it. That mustn't undo a choice made with the keys.
			if p, err := win.GetCursorPos(); err == nil && p != l.mouse {
				l.mouse = p
				l.highlight(l.mouseTarget(lParam))
			}
			win.NotifyMouseLeave(hwnd)
			return 0
		case win.WM_MOUSELEAVE:
			if !l.focused {
				l.highlight(-1, 0)
			}
			return 0
		case win.WM_LBUTTONDOWN, win.WM_LBUTTONDBLCLK:
			l.pressed = true
			return 0
		case win.WM_LBUTTONUP:
			if l.pressed {
				l.pressed = false
				i, part := l.mouseTarget(lParam)
				l.highlight(i, part)
				if i >= 0 && l.rows[i].kind == zoomRow && part != l.stuck {
					l.stuck = part
					l.stuckAt, _ = win.GetCursorPos()
				}
				t.activate(i)
			}
			return 0
		case win.WM_KEYDOWN:
			switch wParam {
			case win.VK_RETURN, win.VK_SPACE:
				// Not if it's held down: it may be the press that opened the list.
				if lParam&win.KF_REPEAT == 0 {
					t.activate(l.box.Chosen())
				}
				return 0
			case win.VK_LEFT:
				t.moveAcross(-1)
				return 0
			case win.VK_RIGHT:
				t.moveAcross(1)
				return 0
			case win.VK_ESCAPE:
				l.closeList()
				return 0
			}
			before := l.box.Chosen()
			r := win.CallWindowProc(l.boxProc, hwnd, msg, wParam, lParam) // e.g. Up and Down
			l.keyboardMoved(before)
			return r
		}
	}
	return win.CallWindowProc(l.boxProc, hwnd, msg, wParam, lParam)
}
