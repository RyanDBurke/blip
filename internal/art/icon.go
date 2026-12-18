package art

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/assets"
	"github.com/RyanDBurke/blip/internal/win"
)

// Custom art file names, looked for in the user's icons folder.
var overrideFiles = []string{"blip-24.png", "blip-16.png"}

// LoadSources returns Blip's art, trimmed of empty margins, biggest first.
//
// If dir holds custom art (blip-24.png and/or blip-16.png), that replaces the
// built-in art entirely. Custom files that can't be read are skipped and
// reported in the returned error; the built-in art is used if none work.
func LoadSources(dir string) ([]*image.NRGBA, error) {
	var custom []*image.NRGBA
	var problems []error
	if dir != "" {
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
	}
	if len(custom) > 0 {
		return custom, errors.Join(problems...)
	}

	builtIn, err := Decode(assets.Blip24)
	if err != nil {
		return nil, fmt.Errorf("built-in art: %w", err) // only if the build is broken
	}
	return []*image.NRGBA{Trim(builtIn)}, errors.Join(problems...)
}

// AUDIT_0033: has unused parts (see docs/audit.md)

// Icons holds a Windows icon for every frame of every state, at one size.
type Icons struct {
	Size   int
	frames map[State][]windows.Handle
}

// NewIcons renders every state's frames at size in the given style and makes
// Windows icons of them. Call Destroy when done.
func NewIcons(sources []*image.NRGBA, size int, ringColor color.NRGBA, style Style) (*Icons, error) {
	ic := &Icons{Size: size, frames: map[State][]windows.Handle{}}
	for _, s := range States {
		for _, fill := range Frames(s) {
			img := RenderStyle(style, sources, size, fill, ringColor)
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
