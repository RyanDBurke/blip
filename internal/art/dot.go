package art

import (
	"image"
	"image/color"
)

// AUDIT_0036: this comment is out of date (see docs/audit.md)

// State is what Blip's dot shows. The tray picks one for all sessions.
type State int

// The states, from least to most urgent.
const (
	Sleeping State = iota // no Claude Code sessions open
	Done                  // finished or ready
	Stopped               // interrupted with Esc
	Working               // a prompt is running
	Needs                 // waiting on the user
)

// States lists every state, in the order above.
var States = []State{Sleeping, Done, Stopped, Working, Needs}

// AUDIT_0037: needs a doc comment that starts with its name (see docs/audit.md)

func (s State) String() string {
	switch s {
	case Sleeping:
		return "sleeping"
	case Done:
		return "done"
	case Stopped:
		return "stopped"
	case Working:
		return "working"
	case Needs:
		return "needs you"
	}
	return "unknown"
}

// Dot fill colors. Green, yellow and red each have a bright and a dim frame,
// so their dots can blink; the tray decides which ones do (TODO_0075).
var (
	sleepingFill = color.NRGBA{0x9E, 0x9E, 0x9E, 0xFF} // gray
	doneFill     = color.NRGBA{0x43, 0xC0, 0x5A, 0xFF} // green
	doneDim      = color.NRGBA{0x21, 0x60, 0x2D, 0xFF} // dim green, about half as bright
	workingFill  = color.NRGBA{0xFF, 0xC4, 0x1A, 0xFF} // yellow
	workingDim   = color.NRGBA{0x8F, 0x6A, 0x00, 0xFF} // dim yellow, the pulse's low point
	needsFill    = color.NRGBA{0xF2, 0x3F, 0x3F, 0xFF} // red
	needsDim     = color.NRGBA{0x7A, 0x1C, 0x1C, 0xFF} // dim red, the blink's low point
)

// Ring colors around the dot. The ring separates the dot from Blip and from
// the taskbar.
var (
	LightRing = color.NRGBA{0xF5, 0xF5, 0xF5, 0xFF}
	DarkRing  = color.NRGBA{0x10, 0x10, 0x10, 0xFF}

	// AUDIT_0033: has unused parts (see docs/audit.md)

	// DefaultRing is used for the README's dark-mode pictures, and by the tray on a
	// dark taskbar (RingFor). Light stands out against
	// the black coat and the dark taskbar.
	DefaultRing = LightRing
)

// RingFor is the ring that stands out against the taskbar or a menu: dark on
// a light one, else light (TODO_0080, TODO_0082).
func RingFor(light bool) color.NRGBA {
	if light {
		return DarkRing
	}
	return LightRing
}

// Frames returns the dot fill colors for a state: bright, then dim, for the
// colored dots (whether each blinks is the user's choice, TODO_0075), and
// one for Sleeping's gray, which never blinks.
func Frames(s State) []color.NRGBA {
	switch s {
	case Working:
		return []color.NRGBA{workingFill, workingDim}
	case Needs:
		return []color.NRGBA{needsFill, needsDim}
	case Done, Stopped:
		// Stopped (interrupted with Esc) shares done's green: in both, Claude is
		// free and nothing waits on the user. The hover text tells them apart.
		return []color.NRGBA{doneFill, doneDim}
	}
	return []color.NRGBA{sleepingFill}
}

// DotSize returns the dot's width (it's square) and its ring thickness for an
// icon of the given size: 6 px at 16–23, 8 px at 24–31, then those doubled.
func DotSize(size int) (dot, ring int) {
	switch {
	case size >= 48:
		return 16, 2
	case size >= 32:
		return 12, 2
	case size >= 24:
		return 8, 1
	}
	return 6, 1
}

// PaintDot paints the state dot into img's bottom-right corner: a ring of
// ringColor around fill, with the corners left unpainted so it reads as round.
func PaintDot(img *image.NRGBA, fill, ringColor color.NRGBA) {
	b := img.Bounds()
	d, ring := DotSize(min(b.Dx(), b.Dy()))
	x0, y0 := b.Max.X-d, b.Max.Y-d
	for j := 0; j < d; j++ {
		for i := 0; i < d; i++ {
			edgeX := i < ring || i >= d-ring
			edgeY := j < ring || j >= d-ring
			switch {
			case edgeX && edgeY:
				// corner: leave whatever is underneath
			case edgeX || edgeY:
				img.SetNRGBA(x0+i, y0+j, ringColor)
			default:
				img.SetNRGBA(x0+i, y0+j, fill)
			}
		}
	}
}

// Render draws one finished icon: the best art for this size, fitted to a
// size×size square, with the dot on top.
func Render(sources []*image.NRGBA, size int, fill, ringColor color.NRGBA) *image.NRGBA {
	img := Fit(Choose(sources, size), size)
	PaintDot(img, fill, ringColor)
	return img
}

// Choose picks which trimmed art to draw at size. It prefers art that fits at
// a whole-number scale, and among those the one drawn biggest; otherwise the
// largest art, which shrinks best. With only the 24×24 art today, it always
// returns that.
func Choose(sources []*image.NRGBA, size int) *image.NRGBA {
	var best *image.NRGBA
	bestDrawn := -1 // width the best art ends up drawn at, if it scales cleanly
	for _, s := range sources {
		w, h := s.Bounds().Dx(), s.Bounds().Dy()
		if w == 0 || h == 0 {
			continue
		}
		drawn := -1
		if scale := min(size/w, size/h); scale >= 1 {
			drawn = w * scale
		}
		switch {
		case best == nil,
			drawn > bestDrawn,
			drawn == bestDrawn && drawn < 0 && w > best.Bounds().Dx():
			best, bestDrawn = s, drawn
		}
	}
	if best == nil {
		return image.NewNRGBA(image.Rect(0, 0, 0, 0))
	}
	return best
}
