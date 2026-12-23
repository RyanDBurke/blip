package art

import (
	"fmt"
	"image"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/win"
)

// Icons holds a Windows icon for every frame of every state, at one size.
type Icons struct {
	frames map[State][]windows.Handle
}

// NewIcons makes Windows icons of every state's frames, for a light or dark
// taskbar that shows icons at size. Call Destroy when done.
func NewIcons(size int, light bool) (*Icons, error) {
	ic := &Icons{frames: map[State][]windows.Handle{}}
	for _, s := range States {
		for _, dim := range frames(s) {
			h, err := Icon(Dot(s, dim, light, size))
			if err != nil {
				ic.Destroy()
				return nil, fmt.Errorf("icon for %s: %w", s, err)
			}
			ic.frames[s] = append(ic.frames[s], h)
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

// Frames returns a state's icons: bright, then dim, for the colored dots,
// which alternate when that color blinks; one for Sleeping.
func (ic *Icons) Frames(s State) []windows.Handle {
	return ic.frames[s]
}

// Destroy frees all the icons.
func (ic *Icons) Destroy() {
	for _, hs := range ic.frames {
		for _, h := range hs {
			win.DestroyIcon(h)
		}
	}
	ic.frames = nil
}
