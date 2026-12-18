package tray

import (
	"image/color"
	"slices"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/art"
	"github.com/RyanDBurke/blip/internal/logfile"
	"github.com/RyanDBurke/blip/internal/overview"
	"github.com/RyanDBurke/blip/internal/setup"
	"github.com/RyanDBurke/blip/internal/win"
)

// The popup shown while the mouse is over an icon (TODO_0083), laid out like
// the menu: grayed Session and Status headings, then a row per session with
// its dot. Windows' own hover text is plain text only, so Blip draws this
// itself. The plain text is still set, for screen readers and as the fallback
// if the popup can't be made.

const (
	hoverClass = "BlipHoverWindow"

	// maxHoverRows is how many sessions the popup lists before "+N more".
	maxHoverRows = 12

	// Sizes at 100% scaling.
	hoverPad    = 12 // around everything
	hoverGap    = 8  // between a dot and its title, and popup and taskbar
	hoverColGap = 28 // between the two columns
	hoverRowPad = 8  // added to a row's height
)

// hoverRow is one line of the popup. Headings and "+N more" have no dot.
type hoverRow struct {
	title, status string
	gray, dot     bool
	state         art.State
}

// AUDIT_0016: shared package state, wired straight to the registry and Windows (see docs/audit.md)

// hover is the popup. Like state, only the tray's own thread touches it.
var hover struct {
	hwnd    windows.HWND // 0 if it couldn't be made
	open    bool
	slot    int  // the icon it's for
	byMouse bool // opened by the mouse, not the keyboard
	rows    []hoverRow
	light   bool
	font    windows.Handle
	dots    map[art.State]windows.Handle

	width, height, rowHeight, textHeight, statusX int
}

// makeHover creates the popup's window, hidden. If it fails, the icons use
// Windows' plain hover text instead.
func makeHover(inst windows.Handle) {
	class := windows.StringToUTF16Ptr(hoverClass)
	wc := win.WNDCLASSEXW{WndProc: windows.NewCallback(hoverProc), Instance: inst, ClassName: class}
	_, err := win.RegisterClassEx(&wc)
	if err == nil {
		hover.hwnd, err = win.CreateHoverWindow(class, inst)
	}
	if err != nil {
		logfile.Printf("hover popup: %v", err)
	}
}

// tipFlags says which hover text icon i uses: Blip's popup, or Windows' own.
func tipFlags() uint32 {
	if hover.hwnd != 0 {
		return win.NIF_TIP
	}
	return win.NIF_TIP | win.NIF_SHOWTIP
}

// hoverRows is what the popup says for an icon's sessions.
func hoverRows(entries []overview.Entry) []hoverRow {
	rows := []hoverRow{{title: "Session", status: "Status", gray: true}}
	if len(entries) == 0 {
		return append(rows, hoverRow{title: overview.NoSessions, status: overview.Sleeping, dot: true, state: art.Sleeping})
	}
	for i, e := range entries {
		if i == maxHoverRows {
			return append(rows, hoverRow{title: overview.More(len(entries) - i), gray: true})
		}
		rows = append(rows, hoverRow{title: shortTitle(e), status: e.Status(), dot: true,
			state: overview.Overall([]overview.Entry{e})})
	}
	return rows
}

// openHover shows the popup for icon i.
func openHover(i int) {
	if hover.hwnd == 0 || i < 0 || i >= len(state.slots) || !state.slots[i].added {
		return
	}
	icon, err := win.NotifyIconRect(state.hwnd, uint32(i+1))
	if err != nil {
		return
	}
	closeHover()
	if hover.font, err = win.MenuFont(); err != nil {
		logfile.Printf("hover popup: %v", err)
		return
	}
	hover.light = setup.LightApps()
	hover.dots = map[art.State]windows.Handle{}
	hover.open, hover.slot, hover.byMouse = true, i, mouseIn(icon)
	hover.rows = hoverRows(state.slots[i].view.Entries)
	layoutHover(icon)
}

// updateHover keeps an open popup in step with its icon, and closes it if the
// mouse has left without Windows saying so.
func updateHover() {
	if !hover.open {
		return
	}
	icon, err := win.NotifyIconRect(state.hwnd, uint32(hover.slot+1))
	if err != nil || !state.slots[hover.slot].added || hover.byMouse && !mouseIn(icon) {
		closeHover()
		return
	}
	if rows := hoverRows(state.slots[hover.slot].view.Entries); !slices.Equal(rows, hover.rows) {
		hover.rows = rows
		layoutHover(icon)
	}
}

// closeHover hides the popup and frees what it drew with.
func closeHover() {
	if !hover.open {
		return
	}
	hover.open = false
	win.ShowWindow(hover.hwnd, windows.SW_HIDE)
	win.DeleteObject(hover.font)
	for _, h := range hover.dots {
		win.DestroyIcon(h)
	}
	hover.dots = nil
}

// mouseIn reports whether the mouse is over r.
func mouseIn(r windows.Rect) bool {
	p, err := win.GetCursorPos()
	return err == nil && p.X >= r.Left && p.X < r.Right && p.Y >= r.Top && p.Y < r.Bottom
}

// scaled is a size at 100% scaling in real pixels.
func scaled(n int) int {
	return n * win.SystemDPI() / 96
}

// layoutHover sizes the popup to its rows and shows it by the icon.
func layoutHover(icon windows.Rect) {
	var titles, statuses int
	win.Measure(hover.hwnd, hover.font, func(c win.Canvas) {
		for _, r := range hover.rows {
			tw, th := c.TextSize(r.title)
			sw, _ := c.TextSize(r.status)
			titles, statuses = max(titles, tw), max(statuses, sw)
			hover.textHeight = max(hover.textHeight, th)
		}
	})
	dot := win.SmallIconSize()
	hover.rowHeight = max(dot, hover.textHeight) + scaled(hoverRowPad)
	hover.statusX = scaled(hoverPad) + dot + scaled(hoverGap) + titles + scaled(hoverColGap)
	hover.width = hover.statusX + statuses + scaled(hoverPad)
	hover.height = len(hover.rows)*hover.rowHeight + scaled(hoverPad)

	work, err := win.WorkArea(icon)
	if err == nil {
		x, y := placeHover(icon, work, hover.width, hover.height, scaled(hoverGap))
		err = win.ShowAt(hover.hwnd, x, y, hover.width, hover.height)
	}
	if err != nil {
		logfile.Printf("hover popup: %v", err)
		closeHover()
	}
}

// placeHover is where a w×h popup goes: centered over the icon, clear of the
// taskbar, or under the icon if there's no room above (a taskbar at the top),
// and always within the screen's sides.
func placeHover(icon, work windows.Rect, w, h, gap int) (x, y int) {
	x = int(icon.Left+icon.Right)/2 - w/2
	x = max(int(work.Left)+gap, min(x, int(work.Right)-gap-w))
	y = int(min(icon.Top, work.Bottom)) - gap - h
	if y < int(work.Top) {
		y = int(max(icon.Bottom, work.Top)) + gap
	}
	return x, y
}

// hoverDot is the icon for a state's dot, made the first time it's needed.
func hoverDot(s art.State) windows.Handle {
	h, ok := hover.dots[s]
	if !ok {
		size := win.SmallIconSize()
		img := art.RenderBigDot(size, art.Frames(s)[0], art.RingFor(hover.light))
		var err error
		if h, err = win.CreateIconFromBGRA(size, size, art.BGRA(img)); err != nil {
			logfile.Printf("hover dot for %s: %v", s, err)
		}
		hover.dots[s] = h
	}
	return h
}

// paintHover draws the popup, in colors close to the menus'.
func paintHover(c win.Canvas) {
	back, text, gray := color.NRGBA{0x2C, 0x2C, 0x2C, 0xFF}, color.NRGBA{0xFF, 0xFF, 0xFF, 0xFF}, color.NRGBA{0x9A, 0x9A, 0x9A, 0xFF}
	if hover.light {
		back, text, gray = color.NRGBA{0xF9, 0xF9, 0xF9, 0xFF}, color.NRGBA{0x1A, 0x1A, 0x1A, 0xFF}, color.NRGBA{0x6E, 0x6E, 0x6E, 0xFF}
	}
	c.Fill(hover.width, hover.height, back)
	dot := win.SmallIconSize()
	left := scaled(hoverPad)
	for i, r := range hover.rows {
		top := scaled(hoverPad)/2 + i*hover.rowHeight
		if r.dot {
			c.Icon(left, top+(hover.rowHeight-dot)/2, dot, hoverDot(r.state))
		}
		col := text
		if r.gray {
			col = gray
		}
		y := top + (hover.rowHeight-hover.textHeight)/2
		c.Text(left+dot+scaled(hoverGap), y, r.title, col)
		c.Text(hover.statusX, y, r.status, col)
	}
}

// hoverProc handles the popup window's messages.
func hoverProc(hwnd windows.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case win.WM_PAINT:
		if hover.open {
			win.Paint(hwnd, hover.font, paintHover)
			return 0
		}
	case win.WM_ERASEBKGND:
		return 1 // paintHover covers everything; erasing first would flicker
	}
	return win.DefWindowProc(hwnd, msg, wParam, lParam)
}
