package tray

import (
	"testing"

	"github.com/RyanDBurke/blip/internal/setup"
	"github.com/RyanDBurke/blip/internal/win"
)

func TestChooseZoom(t *testing.T) {
	for _, tt := range []struct {
		name                       string
		picked, dpi, width, height int
		now, most                  int
	}{
		{"1080p", 100, 96, 1904, 1016, 100, 200},
		{"1080p, zoomed", 150, 96, 1904, 1016, 150, 200},
		{"1080p at 150%", 200, 144, 1896, 984, 150, 150},
		{"1080p at 200%", 200, 192, 1888, 952, 125, 125},
		{"1536p at 150%", 200, 144, 2280, 1440, 200, 200},
		{"a tiny screen", 200, 96, 300, 200, 100, 100},
		{"a narrow screen", 200, 96, 500, 2000, 125, 125},
		{"higher than a list box row can be", 200, 768, 9999, 9999, 100, 100},
		{"nothing picked", 0, 96, 1904, 1016, 100, 200},
	} {
		if got := chooseZoom(tt.picked, tt.dpi, tt.width, tt.height); got.now != tt.now || got.most != tt.most {
			t.Errorf("%s: %+v, want %d of %d", tt.name, got, tt.now, tt.most)
		}
	}
}

func TestZoomStep(t *testing.T) {
	for _, tt := range []struct{ now, most, down, up int }{
		{100, 200, 100, 125}, {150, 200, 125, 175}, {200, 200, 175, 200}, {150, 150, 125, 150}, {100, 100, 100, 100},
	} {
		z := zooming{now: tt.now, most: tt.most}
		if down, up := z.step(-1), z.step(1); down != tt.down || up != tt.up {
			t.Errorf("%d%% of %d%%: − goes to %d%% and + to %d%%, want %d%% and %d%%", tt.now, tt.most, down, up, tt.down, tt.up)
		}
	}
}

// At every zoom and scaling, the list and the menu fit a 1080p screen however
// many sessions are open, and the menu's controls are inside it, side by side.
func TestZoomFitsScreen(t *testing.T) {
	openTestMenu(t)
	defer func(z int) { state.zoom = z }(state.zoom)
	for _, scaling := range []int{100, 125, 150, 200} {
		for _, zoom := range setup.Zooms {
			for _, menu := range []bool{false, true} {
				for _, n := range []int{0, 1, 15, 40} {
					bar := int32(48 * scaling / 100)
					list.work = rect(-9000, -9000, -7080, -7920-bar)
					list.icon = rect(-7200, -7920-bar, -7176, -7920)
					list.screen, state.zoom, list.menu, list.all = 96*scaling/100, zoom, menu, sessions(n)
					if err := fitList(); err != nil {
						t.Fatal(err)
					}
					if r := list.rect; r.Top < list.work.Top || r.Bottom > list.work.Bottom || r.Left < list.work.Left || r.Right > list.work.Right {
						t.Errorf("scaling %d%%, zoom %d%%, menu %v, %d sessions: %+v is outside %+v", scaling, zoom, menu, n, r, list.work)
					}
					if n == 15 && menu && len(list.rows)-len(settingRows(settings{})) < zoomSessions && list.zoom.now > 100 {
						t.Errorf("scaling %d%%, zoom %d%%: only %d rows", scaling, zoom, len(list.rows))
					}
					end := 0
					for _, k := range []rowKind{blinkRow, zoomRow} {
						end = listWidth() / 4 // the title is before it
						for _, s := range controls(k, listWidth()) {
							if s.x < end || s.x+s.w > listWidth()-scaled(listPad) {
								t.Errorf("scaling %d%%, zoom %d%%: control %+v in %d px", scaling, zoom, s, listWidth())
							}
							end = s.x + s.w
						}
					}
				}
			}
		}
	}
}

// After a click on − or + the menu moves, but the mouse stays on the button
// until it really moves away.
func TestZoomButtonStaysUnderMouse(t *testing.T) {
	openTestMenu(t)
	mouse, err := win.GetCursorPos()
	if err != nil {
		t.Skip(err)
	}
	zoom := rowOf(t, zoomRow)
	list.stuck, list.stuckAt = zoomIn, mouse
	if i, part := mouseTarget(point(0)); i != zoom || part != zoomIn {
		t.Errorf("just after a click: row %d, button %d", i, part)
	}
	list.stuckAt.X -= int32(atDPI(stuckNear, list.screen)) + 1
	if i, part := mouseTarget(point(0)); i != 0 || part != 0 || list.stuck != 0 {
		t.Errorf("once the mouse has moved: row %d, button %d", i, part)
	}
	if i, part := mouseTarget(at(controls(zoomRow, listWidth())[0].x+2, zoom, 5)); i != zoom || part != zoomOut {
		t.Errorf("on −: row %d, button %d", i, part)
	}
}
