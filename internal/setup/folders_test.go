package setup

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindFolders(t *testing.T) {
	const dir, file = `C:\local\Blip`, `C:\me\.claude\settings.json`
	failed := errors.New("no such folder")
	tests := []struct {
		name                 string
		dirErr, settingsErr  error
		errHas, errHasNot    []string
		wantDir, wantSetting string
	}{
		{name: "both found", wantDir: dir, wantSetting: file},
		{
			name:      "no Blip folder",
			dirErr:    failed,
			errHas:    []string{"Nothing was changed.", `set LOCALAPPDATA yourself`, `$env:LOCALAPPDATA = "C:\Users\<you>\AppData\Local"`},
			errHasNot: []string{"USERPROFILE", "CLAUDE_CONFIG_DIR", "%!"},
		},
		{
			name:        "no user folder",
			settingsErr: failed,
			errHas:      []string{"Nothing was changed.", `set USERPROFILE yourself`, `$env:USERPROFILE = "C:\Users\<you>"`, "Or set CLAUDE_CONFIG_DIR"},
			errHasNot:   []string{"LOCALAPPDATA", "%!"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotDir, gotSettings, err := findFolders(
				func() (string, error) { return dir, tt.dirErr },
				func() (string, error) { return file, tt.settingsErr })
			if gotDir != tt.wantDir || gotSettings != tt.wantSetting {
				t.Errorf("findFolders = %q, %q, want %q, %q", gotDir, gotSettings, tt.wantDir, tt.wantSetting)
			}
			if tt.errHas == nil {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				return
			}
			if !errors.Is(err, failed) {
				t.Fatalf("error = %v, want it to wrap the cause", err)
			}
			for _, s := range tt.errHas {
				if !strings.Contains(err.Error(), s) {
					t.Errorf("error doesn't contain %q:\n%v", s, err)
				}
			}
			for _, s := range tt.errHasNot {
				if strings.Contains(err.Error(), s) {
					t.Errorf("error contains %q:\n%v", s, err)
				}
			}
		})
	}
}

// Windows knows both folders even with every variable empty. (This only
// looks at the paths, which are then the real ones.)
func TestFindFoldersWithoutVariables(t *testing.T) {
	for _, name := range []string{"LOCALAPPDATA", "USERPROFILE", "CLAUDE_CONFIG_DIR"} {
		t.Setenv(name, "")
	}
	dir, settings, err := FindFolders()
	if err != nil || !filepath.IsAbs(dir) || !filepath.IsAbs(settings) {
		t.Errorf("FindFolders() = %q, %q, %v, want full paths", dir, settings, err)
	}
}
