package setup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// The steps of install and uninstall, and what happens when one fails. Each
// call to the fake system is listed with what Blip had in place at that moment:
// its new programs, its hooks and its hooks in WSL.

const userModel = `{"model": "opus"}`

// watch makes o's fake system list what's in place at each call, and returns it
// with a function that says what's in place now.
func watch(o Options, distro *fakeDistro) (s *fakeSystem, inPlace func() string) {
	inPlace = func() string {
		var there []string
		if data, _ := os.ReadFile(filepath.Join(o.DataDir, "blip-tray.exe")); strings.HasSuffix(string(data), "new") {
			there = append(there, "programs")
		}
		if data, _ := os.ReadFile(o.Settings); strings.Contains(string(data), "blip.exe") {
			there = append(there, "hooks")
		}
		if strings.Contains(distro.files[wslSettings], "blip.exe") {
			there = append(there, "WSL")
		}
		return strings.Join(there, "+")
	}
	s = o.System.(*fakeSystem)
	s.inPlace = inPlace
	return s, inPlace
}

// readOnly makes the settings file one that can't be replaced.
func readOnly(t *testing.T, path string) {
	t.Helper()
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
}

// useUpBackups takes every name a backup could have.
func useUpBackups(t *testing.T, o Options) {
	t.Helper()
	base := strings.TrimSuffix(BackupPath(o.Settings, o.Now), ".bak")
	writeFile(t, base+".bak", "")
	for i := 2; i <= 100; i++ {
		writeFile(t, fmt.Sprintf("%s-%d.bak", base, i), "")
	}
}

func TestInstallSteps(t *testing.T) {
	failed := errors.New("it failed")
	all := []string{"stop tray ()", "start tray (programs)", "add to Installed apps (programs+hooks+WSL)"}
	tests := []struct {
		name  string
		spoil func(t *testing.T, o *Options, s *fakeSystem, d *fakeDistro)
		did   []string
		left  string // what's in place at the end
		err   string // "" for none
		says  string
	}{
		{"all well", func(*testing.T, *Options, *fakeSystem, *fakeDistro) {},
			all, "programs+hooks+WSL", "", "Done."},
		{"Blip isn't running", func(_ *testing.T, _ *Options, s *fakeSystem, _ *fakeDistro) { s.tray = false },
			all[2:], "programs+hooks+WSL", "", "Done."},
		{"answer no", func(_ *testing.T, o *Options, _ *fakeSystem, _ *fakeDistro) { o.In = strings.NewReader("n\n") },
			nil, "", "", "Nothing was changed."},
		{"old tray doesn't close", func(_ *testing.T, _ *Options, s *fakeSystem, _ *fakeDistro) { s.trayStays = true },
			[]string{all[0], all[2]}, "programs+hooks+WSL", "", "the old one didn't close"},
		{"new tray doesn't start", func(_ *testing.T, _ *Options, s *fakeSystem, _ *fakeDistro) { s.startErr = failed },
			all, "programs+hooks+WSL", "", "the new Blip didn't start in the tray: it failed"},
		// Blip stays closed, though blip.exe may be updated already.
		{"copy fails", func(t *testing.T, o *Options, _ *fakeSystem, _ *fakeDistro) {
			t.Cleanup(hold(t, filepath.Join(o.DataDir, "blip-tray.exe"), windows.FILE_SHARE_READ))
		}, all[:1], "", "Claude Code's settings were not changed", ""},
		// Blip isn't in Installed apps, and the distro isn't tried.
		{"backup fails", func(t *testing.T, o *Options, _ *fakeSystem, _ *fakeDistro) { useUpBackups(t, *o) },
			all[:2], "programs", "back up settings", "Copied Blip's programs"},
		{"settings can't be written", func(t *testing.T, o *Options, _ *fakeSystem, _ *fakeDistro) { readOnly(t, o.Settings) },
			all[:2], "programs", "write ", "Copied Blip's programs"},
		{"WSL fails", func(_ *testing.T, _ *Options, _ *fakeSystem, d *fakeDistro) { d.cantWrite = failed },
			[]string{all[0], all[1], "add to Installed apps (programs+hooks)"}, "programs+hooks", "", "Couldn't add Blip's hooks in Ubuntu"},
		{"Installed apps fails", func(_ *testing.T, _ *Options, s *fakeSystem, _ *fakeDistro) { s.appErr = failed },
			all, "programs+hooks+WSL", "", "Couldn't list Blip in Settings → Apps → Installed apps: it failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o, out := testOptions(t, "y\n")
			for _, name := range Programs {
				writeFile(t, filepath.Join(o.DataDir, name), "old")
			}
			unzipped(t, &o, "new")
			writeFile(t, o.Settings, userModel)
			d := distroWith(userModel)
			o.WSL = fakeWSL(map[string]*fakeDistro{"Ubuntu": d})
			s, inPlace := watch(o, d)
			s.tray = true
			tt.spoil(t, &o, s, d)

			err := Install(o)
			checkSteps(t, s.did, tt.did, inPlace(), tt.left, err, tt.err)
			if !strings.Contains(out.String(), tt.says) {
				t.Errorf("doesn't say %q:\n%s", tt.says, out)
			}
		})
	}
}

// With nothing to install, only the Installed apps entry is brought up to date.
func TestInstallAgainSteps(t *testing.T) {
	o, _ := testOptions(t, "y\n")
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	s := o.System.(*fakeSystem)
	s.tray, s.did = true, nil
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	if want := []string{"add to Installed apps"}; !slices.Equal(s.did, want) {
		t.Errorf("did %q, want %q", s.did, want)
	}
}

func TestUninstallSteps(t *testing.T) {
	failed := errors.New("it failed")
	all := []string{"lock tray (programs)", "delete folder (programs)", "clear registry ()", "release tray ()"}
	folderStays := []string{all[0], all[1], "clear registry (programs)", "release tray (programs)"}
	broken := "{\"hooks\": {\"Stop\": [{\"hooks\": [{\n\"command\": \"C:/x/Blip/blip.exe\", \"args\": [\"hook\"]"
	tests := []struct {
		name  string
		spoil func(t *testing.T, o *Options, s *fakeSystem, d *fakeDistro)
		did   []string
		left  string
		err   string
	}{
		{"all well", func(*testing.T, *Options, *fakeSystem, *fakeDistro) {}, all, "", ""},
		{"answer no", func(_ *testing.T, o *Options, _ *fakeSystem, _ *fakeDistro) { o.In = strings.NewReader("n\n") },
			nil, "programs+hooks+WSL", ""},
		{"backup fails", func(t *testing.T, o *Options, _ *fakeSystem, _ *fakeDistro) { useUpBackups(t, *o) },
			nil, "programs+hooks+WSL", "nothing was changed"},
		{"tray won't close", func(_ *testing.T, _ *Options, s *fakeSystem, _ *fakeDistro) { s.trayStays = true },
			all[:1], "programs", "End blip-tray.exe in Task Manager"},
		{"folder in use", func(_ *testing.T, _ *Options, s *fakeSystem, _ *fakeDistro) { s.deleteErr = failed },
			folderStays, "programs", "it failed"},
		{"registry fails", func(_ *testing.T, _ *Options, s *fakeSystem, _ *fakeDistro) { s.clearErr = failed },
			all, "", "it failed"},
		{"settings can't be written", func(t *testing.T, o *Options, _ *fakeSystem, _ *fakeDistro) { readOnly(t, o.Settings) },
			[]string{"lock tray (programs+hooks)", "delete folder (programs+hooks)", "clear registry (hooks)", "release tray (hooks)"},
			"hooks", "still has Blip's hooks"},
		{"settings are broken", func(t *testing.T, o *Options, _ *fakeSystem, _ *fakeDistro) { writeFile(t, o.Settings, broken) },
			[]string{"lock tray (programs+hooks)", "delete folder (programs+hooks)", "clear registry (hooks)", "release tray (hooks)"},
			"hooks", "Delete line 2 by hand"},
		{"WSL fails", func(_ *testing.T, _ *Options, _ *fakeSystem, d *fakeDistro) { d.cantWrite = failed },
			[]string{"lock tray (programs+WSL)", "delete folder (programs+WSL)", "clear registry (WSL)", "release tray (WSL)"},
			"WSL", wslSettings + " in Ubuntu still has Blip's hooks"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o, _ := testOptions(t, "y\n")
			unzipped(t, &o, "new")
			writeFile(t, o.Settings, userModel)
			d := distroWith(userModel)
			o.WSL = fakeWSL(map[string]*fakeDistro{"Ubuntu": d})
			if err := Install(o); err != nil {
				t.Fatal(err)
			}
			o.BlipExe = filepath.Join(o.DataDir, "blip.exe")
			o.In = strings.NewReader("y\n")
			s, inPlace := watch(o, d)
			s.tray, s.did = true, nil
			tt.spoil(t, &o, s, d)

			err := Uninstall(o)
			checkSteps(t, s.did, tt.did, inPlace(), tt.left, err, tt.err)
			if _, statErr := os.Stat(s.UninstallLog()); (statErr == nil) != (err != nil) {
				t.Errorf("the error is in a file: %v, want %v", statErr == nil, err != nil)
			}
		})
	}
}

func checkSteps(t *testing.T, did, wantDid []string, left, wantLeft string, err error, wantErr string) {
	t.Helper()
	if !slices.Equal(did, wantDid) {
		t.Errorf("did  %q\nwant %q", did, wantDid)
	}
	if left != wantLeft {
		t.Errorf("left in place: %q, want %q", left, wantLeft)
	}
	if (err != nil) != (wantErr != "") || err != nil && !strings.Contains(err.Error(), wantErr) {
		t.Errorf("error: %v, want %q", err, wantErr)
	}
}
