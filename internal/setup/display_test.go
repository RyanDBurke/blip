package setup

import "testing"

func TestBlinks(t *testing.T) {
	// Green is steady and yellow and red blink until the user changes them
	// (TODO_0075); changing one flips it.
	byDefault := map[Color]bool{Green: false, Yellow: true, Red: true}
	for _, c := range Colors {
		if blinkSettings[c].value == "" {
			t.Errorf("color %d has no registry value", c)
		}
		if got := blinks(c, false); got != byDefault[c] {
			t.Errorf("color %d by default: blinks = %v, want %v", c, got, byDefault[c])
		}
		if got := blinks(c, true); got == byDefault[c] {
			t.Errorf("color %d changed: blinks = %v, want %v", c, got, !byDefault[c])
		}
	}
}
