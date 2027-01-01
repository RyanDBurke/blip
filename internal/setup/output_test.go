package setup

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// TestOutput checks everything install and uninstall print, word for word,
// against testdata/output, where <dir> stands for the test's folder. After
// changing the text on purpose, write the files again and check what changed:
//
//	$env:BLIP_UPDATE_OUTPUT = 1; go test ./internal/setup -run TestOutput; $env:BLIP_UPDATE_OUTPUT = $null
func TestOutput(t *testing.T) {
	const opus = `{"model": "opus"}`
	brokenHooks := "{\n  \"hooks\": {\n    \"Stop\": [{\"hooks\": [{\"type\": \"command\",\n" +
		"      \"command\": \"C:/Users/x/AppData/Local/Blip/blip.exe\", \"args\": [\"hook\"]}]}]\n  },\n  \"model\": \n}\n"
	claude := func(version string, err error) func() (string, error) {
		return func() (string, error) { return version, err }
	}
	// install is a setup step: Blip is already installed, as o says.
	install := func(t *testing.T, o *Options) {
		t.Helper()
		before := *o
		before.Yes = true
		if err := Install(before); err != nil {
			t.Fatal(err)
		}
		o.Now = o.Now.Add(time.Minute)
	}

	tests := []struct {
		name  string // the file's name too; what comes before the first "-" is what runs
		setUp func(t *testing.T, o *Options)
	}{
		{"install-first", func(*testing.T, *Options) {}},
		{"install-into-settings", func(t *testing.T, o *Options) {
			writeFile(t, o.Settings, userSettings)
		}},
		{"install-answer-no", func(t *testing.T, o *Options) {
			writeFile(t, o.Settings, mustNormalize(t, userSettings))
			o.In = strings.NewReader("n\n")
		}},
		{"install-again", install},
		{"install-older-hooks", func(t *testing.T, o *Options) {
			writeFile(t, o.Settings, `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"`+HookCommand(o.BlipExe)+`","args":["hook"]}]}]}}`)
		}},
		{"install-from-download", func(t *testing.T, o *Options) {
			unzipped(t, o, "v1")
		}},
		{"install-newer-download", func(t *testing.T, o *Options) {
			unzipped(t, o, "v1")
			install(t, o)
			unzipped(t, o, "v2")
			o.System.(*fakeSystem).tray = true
		}},
		{"install-old-tray-stays", func(t *testing.T, o *Options) {
			unzipped(t, o, "v1")
			s := o.System.(*fakeSystem)
			s.tray, s.trayStays = true, true
		}},
		{"install-new-tray-fails", func(t *testing.T, o *Options) {
			unzipped(t, o, "v1")
			s := o.System.(*fakeSystem)
			s.tray, s.startErr = true, errors.New("it hasn't appeared after 5s")
		}},
		{"install-installed-apps-fails", func(_ *testing.T, o *Options) {
			o.System.(*fakeSystem).appErr = errors.New("access denied")
		}},
		{"install-broken-settings", func(t *testing.T, o *Options) {
			writeFile(t, o.Settings, `{"model": `)
		}},
		{"install-edit-during-question", func(t *testing.T, o *Options) {
			writeFile(t, o.Settings, opus)
			o.In = &editWhileAsked{settings: o.Settings, contents: `{"model": "opus", "theme": "dark"}`}
		}},
		{"install-old-claude", func(_ *testing.T, o *Options) {
			o.ClaudeVersion = claude("2.1.334", nil)
		}},
		{"install-unknown-claude", func(_ *testing.T, o *Options) {
			o.ClaudeVersion = claude("", errors.New("not in PATH"))
		}},
		{"install-wsl", func(_ *testing.T, o *Options) {
			old := distroWith(opus)
			old.version = "2.1.220 (Claude Code)"
			o.WSL = fakeWSL(map[string]*fakeDistro{"Debian": {files: map[string]string{}}, "Empty": {noClaude: true}, "Ubuntu": old})
		}},
		{"install-wsl-cannot", func(_ *testing.T, o *Options) {
			noInterop, broken, shared, full := distroWith(opus), distroWith(`{"model": `), distroWith(opus), distroWith(opus)
			noInterop.noInterop = true
			shared.folder = filepath.Dir(o.Settings)
			full.cantWrite = errors.New("disk full")
			o.WSL = fakeWSL(map[string]*fakeDistro{"A-gone": {broken: errors.New("the disk is missing")},
				"B-no-interop": noInterop, "C-broken": broken, "D-shared": shared, "E-full": full})
		}},

		{"uninstall-all", install},
		{"uninstall-answer-no", func(t *testing.T, o *Options) {
			install(t, o)
			o.In = strings.NewReader("n\n")
		}},
		{"uninstall-no-hooks", func(t *testing.T, o *Options) {
			writeFile(t, o.Settings, opus)
		}},
		{"uninstall-nothing-there", func(t *testing.T, o *Options) {
			if err := os.RemoveAll(o.DataDir); err != nil {
				t.Fatal(err)
			}
			*o.System.(*fakeSystem) = fakeSystem{root: filepath.Dir(o.DataDir)}
		}},
		{"uninstall-broken-settings", func(t *testing.T, o *Options) {
			writeFile(t, o.Settings, brokenHooks)
		}},
		{"uninstall-broken-without-hooks", func(t *testing.T, o *Options) {
			writeFile(t, o.Settings, `{"model": `)
		}},
		{"uninstall-edit-during-question", func(t *testing.T, o *Options) {
			writeFile(t, o.Settings, opus)
			install(t, o)
			o.In = &editWhileAsked{settings: o.Settings, contents: strings.Replace(readFile(t, o.Settings), `"opus"`, `"sonnet"`, 1)}
		}},
		{"uninstall-hooks-gone-during-question", func(t *testing.T, o *Options) {
			install(t, o)
			o.In = &editWhileAsked{settings: o.Settings, contents: opus}
		}},
		{"uninstall-from-download", func(t *testing.T, o *Options) {
			unzipped(t, o, "v1")
			install(t, o)
		}},
		{"uninstall-tray-stays", func(t *testing.T, o *Options) {
			install(t, o)
			o.System.(*fakeSystem).trayStays = true
		}},
		{"uninstall-folder-in-use", func(t *testing.T, o *Options) {
			install(t, o)
			o.System.(*fakeSystem).deleteErr = &folderError{o.DataDir, windows.ERROR_SHARING_VIOLATION}
		}},
		{"uninstall-registry-and-wsl-fail", func(t *testing.T, o *Options) {
			d := distroWith(opus)
			o.WSL = fakeWSL(map[string]*fakeDistro{"Ubuntu": d})
			install(t, o)
			d.cantWrite = errors.New("disk full")
			o.System.(*fakeSystem).clearErr = errors.New("remove saved settings: access denied")
		}},
		{"uninstall-wsl", func(t *testing.T, o *Options) {
			gone, full := distroWith(opus), distroWith(opus)
			o.WSL = fakeWSL(map[string]*fakeDistro{"A-gone": gone, "B-full": full, "C-well": distroWith(opus)})
			install(t, o)
			gone.broken = errors.New("the disk is missing")
			full.cantWrite = errors.New("disk full")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o, out := testOptions(t, "y\n")
			run := Install
			if what, _, _ := strings.Cut(tt.name, "-"); what == "uninstall" {
				run = Uninstall
				writeFile(t, filepath.Join(o.DataDir, "sessions", "x.json"), "{}")
				system := o.System.(*fakeSystem)
				system.tray, system.startup, system.saved, system.apps = true, true, true, true
			}
			tt.setUp(t, &o)
			out.Reset()
			err := run(o)
			got := out.String()
			if err != nil {
				got += "ERROR: " + err.Error() + "\n"
			}
			dir := filepath.Dir(o.DataDir)
			got = strings.NewReplacer(dir, "<dir>", filepath.ToSlash(dir), "<dir>").Replace(got)

			file := filepath.Join("testdata", "output", tt.name+".txt")
			if os.Getenv("BLIP_UPDATE_OUTPUT") != "" {
				writeFile(t, file, got)
			}
			if want := readFile(t, file); got != want {
				t.Errorf("the text changed. Got:\n%s\nWant:\n%s", got, want)
			}
		})
	}
}
