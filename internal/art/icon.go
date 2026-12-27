package art

import (
	"fmt"
	"image"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/win"
)

// Icons holds a Windows icon for everything a tray icon can show, at one size.
type Icons struct {
	byName map[string]windows.Handle // by picture (Dots.name): states can share one
}

// NewIcons makes Windows icons of every dot and pair of dots, bright and dim,
// for a light or dark taskbar that shows icons at size. Call Destroy when done.
func NewIcons(size int, light bool) (*Icons, error) {
	ic := &Icons{byName: map[string]windows.Handle{}}
	add := func(d Dots, frontDim, backDim bool) error {
		name := d.name(frontDim, backDim)
		if ic.byName[name] != 0 {
			return nil
		}
		h, err := Icon(d.Picture(frontDim, backDim, light, size))
		if err != nil {
			return fmt.Errorf("icon for %s: %w", name, err)
		}
		ic.byName[name] = h
		return nil
	}
	for _, front := range States {
		for _, frontDim := range frames(front) {
			err := add(Dots{Front: front}, frontDim, false)
			for _, back := range States {
				for _, backDim := range frames(back) {
					if front.color() == back.color() && frontDim != backDim {
						continue // one color's dots blink together, so there's no such picture
					}
					if err == nil {
						err = add(Dots{Front: front, Two: true, Back: back}, frontDim, backDim)
					}
				}
			}
			if err != nil {
				ic.Destroy()
				return nil, err
			}
		}
	}
	return ic, nil
}

// frames says whether each of a state's frames is the dim one: bright, then
// dim, for the colored dots (whether each blinks is the user's choice), and
// only bright for Sleeping's gray, which never blinks.
func frames(s State) []bool {
	if s == Sleeping {
		return []bool{false}
	}
	return []bool{false, true}
}

// Icon makes a Windows icon of img, the size img is: Windows scales it where
// that isn't the size shown. Free it with win.DestroyIcon.
func Icon(img *image.NRGBA) (windows.Handle, error) {
	return win.CreateIconFromBGRA(img.Bounds().Dx(), img.Bounds().Dy(), BGRA(img))
}

// Get returns the icon for d, each dot bright or dim. Gray is never dim, and
// two dots of the same color are both bright or both dim.
func (ic *Icons) Get(d Dots, frontDim, backDim bool) windows.Handle {
	return ic.byName[d.name(frontDim, backDim)]
}

// Destroy frees all the icons.
func (ic *Icons) Destroy() {
	for _, h := range ic.byName {
		win.DestroyIcon(h)
	}
	ic.byName = nil
}
