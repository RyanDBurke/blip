// Package assets holds files that are built into Blip's programs.
//
// They live in their own package because //go:embed can only reach files in
// the package's own folder or below. Any package can import assets to use them.
package assets

import _ "embed" // the blank import enables the //go:embed directive below

// Blip24 is Blip's 24×24 art as PNG bytes, with no status dot.
//
// Issue #63: add the hand-tuned 16×16 art here once it exists.
//
//go:embed icons/24/blip.png
var Blip24 []byte

// Blip outlined on a square of a state's color, 24×24, as PNG bytes: green for
// done, yellow for working, red for needs you. Only the background differs.
var (
	//go:embed icons/24/blip-green.png
	BlipGreen24 []byte
	//go:embed icons/24/blip-yellow.png
	BlipYellow24 []byte
	//go:embed icons/24/blip-red.png
	BlipRed24 []byte
)
