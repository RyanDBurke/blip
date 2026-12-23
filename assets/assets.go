// Package assets holds files that are built into Blip's programs.
//
// They live in their own package because //go:embed can only reach files in
// the package's own folder or below. Any package can import assets to use them.
package assets

import "embed"

// Dots holds the tray's and menus' pictures, ready-made for every icon size:
// icons/dot/<size>/<name>.png. tools/appicon makes them; package art picks one.
//
//go:embed icons/dot
var Dots embed.FS
