package tray

import (
	"image"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/art"
	"github.com/RyanDBurke/blip/internal/logfile"
	"github.com/RyanDBurke/blip/internal/setup"
	"github.com/RyanDBurke/blip/internal/win"
)

// menuDots puts the state dots beside menu items, the same dots the taskbar
// shows (TODO_0082). Pictures rather than emoji, which menus draw in one color.
// Make one for each menu and destroy it after the menu.
type menuDots struct {
	light   bool // the menu is light, so the dots need a dark ring
	bitmaps []windows.Handle
}

// newMenuDots also makes the menu about to open dark or light, like the user's
// apps (TODO_0079). If that fails the menu is light.
func newMenuDots() *menuDots {
	return &menuDots{light: win.FollowMenuTheme() != nil || setup.LightApps()}
}

// add puts s's dot beside the menu item with the given ID.
func (d *menuDots) add(menu windows.Handle, id uint32, s art.State) {
	d.set(menu, id, art.RenderBigDot(win.SmallIconSize(), art.Frames(s)[0], art.RingFor(d.light)))
}

// addTicked is add for an item that can be ticked: Windows shows the picture
// in place of the item's own tick, so the picture has one.
func (d *menuDots) addTicked(menu windows.Handle, id uint32, s art.State, on bool) {
	mark := art.NoMark
	if on {
		mark = art.Tick
	}
	d.addMarked(menu, id, mark, art.DotOnly, s)
}

// addStyle puts an example of a tray icon style beside a menu item, showing
// the done state, with a bullet if it's the style in use (TODO_0084).
func (d *menuDots) addStyle(menu windows.Handle, id uint32, style art.Style, inUse bool) {
	mark := art.NoMark
	if inUse {
		mark = art.Bullet
	}
	d.addMarked(menu, id, mark, style, art.Done)
}

func (d *menuDots) addMarked(menu windows.Handle, id uint32, mark art.Mark, style art.Style, s art.State) {
	ring := art.RingFor(d.light)
	icon := art.RenderStyle(style, state.sources, win.SmallIconSize(), art.Frames(s)[0], ring)
	d.set(menu, id, art.RenderMarked(mark, icon, ring))
}

// set puts img beside a menu item. The item's text names the state too, so if
// this fails the menu still works.
func (d *menuDots) set(menu windows.Handle, id uint32, img *image.NRGBA) {
	bmp, err := win.CreateMenuBitmap(img.Bounds().Dx(), img.Bounds().Dy(), art.BGRA(img))
	if err == nil {
		d.bitmaps = append(d.bitmaps, bmp)
		err = win.SetMenuBitmap(menu, id, bmp)
	}
	if err != nil {
		logfile.Printf("menu dot: %v", err)
	}
}

// destroy frees the pictures. The menu must be gone first.
func (d *menuDots) destroy() {
	for _, bmp := range d.bitmaps {
		win.DeleteObject(bmp)
	}
}
