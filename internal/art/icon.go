package art

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/win"
)

// Custom art file names, looked for in the user's icons folder.
var overrideFiles = []string{"blip-24.png", "blip-16.png"}

// LoadCustom returns the user's custom art from dir (blip-24.png and/or
// blip-16.png), trimmed of empty margins, biggest first, or nil if there is
// none. Files that can't be read are skipped and reported in the returned error.
func LoadCustom(dir string) ([]*image.NRGBA, error) {
	var custom []*image.NRGBA
	var problems []error
	for _, name := range overrideFiles {
		path := filepath.Join(dir, name)
		b, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err == nil {
			var img *image.NRGBA
			if img, err = Decode(b); err == nil {
				custom = append(custom, Trim(img))
				continue
			}
		}
		problems = append(problems, fmt.Errorf("custom icon %s: %w", path, err))
	}
	return custom, errors.Join(problems...)
}

// Issue #60: has unused parts

// Icons holds a Windows icon for every frame of every state, at one size.
type Icons struct {
	Size   int
	frames map[State][]windows.Handle
}

// NewIcons renders every state's frames at size in the given style and makes
// Windows icons of them. custom is the user's art, if any (LoadCustom). Call
// Destroy when done.
func NewIcons(custom []*image.NRGBA, size int, ringColor color.NRGBA, style Style) (*Icons, error) {
	ic := &Icons{Size: size, frames: map[State][]windows.Handle{}}
	for _, s := range States {
		for _, fill := range Frames(s) {
			img := RenderStyle(style, custom, size, s, fill, ringColor)
			h, err := win.CreateIconFromBGRA(size, size, BGRA(img))
			if err != nil {
				ic.Destroy()
				return nil, fmt.Errorf("icon for %s: %w", s, err)
			}
			ic.frames[s] = append(ic.frames[s], h)
		}
	}
	return ic, nil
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
