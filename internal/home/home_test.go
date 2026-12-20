package home

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestDir(t *testing.T) {
	const fromWindows = `C:\Users\me\AppData\Local`
	failed := errors.New("no such folder")
	tests := []struct {
		name    string
		env     string
		windows string // what Windows answers
		err     error  // or how it fails
		want    string
		asks    bool
		errHas  string
	}{
		{name: "set", env: `D:\test`, want: `D:\test\Blip`},
		{name: "network folder", env: `\\server\share\me`, want: `\\server\share\me\Blip`},
		{name: "missing", windows: fromWindows, want: fromWindows + `\Blip`, asks: true},
		{name: "relative", env: `rel`, windows: fromWindows, want: fromWindows + `\Blip`, asks: true},
		{name: "no drive", env: `\rooted`, windows: fromWindows, want: fromWindows + `\Blip`, asks: true},
		{name: "drive but relative", env: `C:rel`, windows: fromWindows, want: fromWindows + `\Blip`, asks: true},
		{name: "missing, Windows fails", err: failed, asks: true, errHas: "LOCALAPPDATA environment variable isn't set"},
		{name: "relative, Windows fails", env: `rel`, err: failed, asks: true, errHas: `is "rel", which isn't a full path`},
		{name: "Windows answers a relative path", windows: `rel`, asks: true, errHas: `it answered "rel"`},
		{name: "Windows answers nothing", asks: true, errHas: `it answered ""`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asked := false
			got, err := dir(tt.env, func() (string, error) {
				asked = true
				return tt.windows, tt.err
			})
			if got != tt.want {
				t.Errorf("dir = %q, want %q", got, tt.want)
			}
			if asked != tt.asks {
				t.Errorf("asked Windows = %v, want %v", asked, tt.asks)
			}
			if tt.errHas == "" {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.errHas) {
				t.Errorf("error = %v, want it to contain %q", err, tt.errHas)
			}
			if tt.err != nil && !errors.Is(err, tt.err) {
				t.Errorf("error %v doesn't wrap Windows' reason", err)
			}
		})
	}
}

// Windows really does know the folder without the variable.
func TestDirAsksWindows(t *testing.T) {
	t.Setenv("LOCALAPPDATA", "")
	got, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(got) || filepath.Base(got) != "Blip" {
		t.Errorf("Dir() = %q, want a full path to a folder named Blip", got)
	}
}
