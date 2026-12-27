package tray

import (
	"slices"
	"testing"

	"github.com/RyanDBurke/blip/internal/art"
	"github.com/RyanDBurke/blip/internal/setup"
)

func TestBlinkFrames(t *testing.T) {
	defaults := map[setup.Color]bool{setup.Red: true, setup.Yellow: true}
	one := func(s art.State) art.Dots { return art.Dots{Front: s} }
	two := func(front, back art.State) art.Dots { return art.Dots{Front: front, Two: true, Back: back} }
	bright := frame{}
	tests := []struct {
		name  string
		dots  art.Dots
		blink map[setup.Color]bool
		want  []frame
	}{
		{"one dot that blinks", one(art.Working), defaults, []frame{bright, {frontDim: true}}},
		{"one that doesn't", one(art.Done), defaults, []frame{bright}},
		{"asleep", one(art.Sleeping), defaults, []frame{bright}},
		{"only the back dot blinks", two(art.Done, art.Working), defaults, []frame{bright, {backDim: true}}},
		{"only the front dot blinks", two(art.Needs, art.Stopped), defaults, []frame{bright, {frontDim: true}}},
		{"both blink", two(art.Working, art.Needs), defaults, []frame{bright, {frontDim: true, backDim: true}}},
		{"neither blinks", two(art.Done, art.Sleeping), defaults, []frame{bright}},
		{"both turned off", two(art.Working, art.Needs), nil, []frame{bright}},
		{"green turned on", two(art.Done, art.Working), map[setup.Color]bool{setup.Green: true}, []frame{bright, {frontDim: true}}},
	}
	for _, tt := range tests {
		if got := blinkFrames(tt.dots, tt.blink); !slices.Equal(got, tt.want) {
			t.Errorf("%s: %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

// Whatever the user picks under Blinking dots, every frame of every icon has a
// picture, and a dot is only ever dim if its own color blinks.
func TestBlinkFramesHavePictures(t *testing.T) {
	icons, err := art.NewIcons(16, false)
	if err != nil {
		t.Fatal(err)
	}
	defer icons.Destroy()

	var all []art.Dots
	for _, front := range art.States {
		all = append(all, art.Dots{Front: front})
		for _, back := range art.States {
			all = append(all, art.Dots{Front: front, Two: true, Back: back})
		}
	}
	for n := range 8 { // every combination of the three settings
		blink := map[setup.Color]bool{setup.Red: n&1 != 0, setup.Yellow: n&2 != 0, setup.Green: n&4 != 0}
		blinks := func(s art.State) bool {
			c, colored := dotColor(s)
			return colored && blink[c]
		}
		for _, d := range all {
			for i, f := range blinkFrames(d, blink) {
				if icons.Get(d, f.frontDim, f.backDim) == 0 {
					t.Errorf("blink %v: no picture for %+v, %+v", blink, d, f)
				}
				if i == 0 && f != (frame{}) {
					t.Errorf("blink %v: %+v starts with %+v, not bright", blink, d, f)
				}
				if f.frontDim && !blinks(d.Front) || f.backDim && !(d.Two && blinks(d.Back)) {
					t.Errorf("blink %v: %+v dims a dot that doesn't blink: %+v", blink, d, f)
				}
			}
		}
	}
}
