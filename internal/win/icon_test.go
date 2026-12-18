package win

import (
	"bytes"
	"testing"
)

func TestPremultiply(t *testing.T) {
	in := []byte{
		10, 20, 30, 255, // opaque: unchanged
		200, 100, 0, 128, // about half
		9, 9, 9, 0, // clear: black
	}
	want := []byte{10, 20, 30, 255, 100, 50, 0, 128, 0, 0, 0, 0}
	if got := premultiply(in); !bytes.Equal(got, want) {
		t.Errorf("premultiply = %v, want %v", got, want)
	}
}
