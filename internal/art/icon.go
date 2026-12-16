package art

import (
	"golang.org/x/sys/windows"

	"github.com/RyanDBurke/blip/internal/win"
)

// Icon makes a size×size Windows icon from PNG art: it trims the art's empty
// margin, then fits it to the square. Free the icon with win.DestroyIcon.
//
// TODO022: add the state dot and custom icon overrides.
func Icon(pngBytes []byte, size int) (windows.Handle, error) {
	img, err := Decode(pngBytes)
	if err != nil {
		return 0, err
	}
	fitted := Fit(Trim(img), size)
	return win.CreateIconFromBGRA(size, size, BGRA(fitted))
}
