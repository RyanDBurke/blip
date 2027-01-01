package setup

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// planOptions are testOptions for planning and applying alone: there's nowhere to
// print or to read an answer from, so using either would crash.
func planOptions(t *testing.T) (o Options, s *fakeSystem) {
	t.Helper()
	o, _ = testOptions(t, "")
	o.In, o.Out = nil, nil
	return o, o.System.(*fakeSystem)
}

// reports collects what's reported.
type reports []string

func (r *reports) add(text string) { *r = append(*r, text) }

// files lists everything in dir, with its contents.
func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	found := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			found[path] = readFile(t, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// checkUnchanged returns a function that fails if anything changed since.
func checkUnchanged(t *testing.T, s *fakeSystem) func() {
	t.Helper()
	before := files(t, s.root)
	s.did = nil
	return func() {
		t.Helper()
		after := files(t, s.root)
		if len(s.did) > 0 || len(after) != len(before) {
			t.Errorf("planning did %q and left %d files, not %d", s.did, len(after), len(before))
		}
		for path, text := range before {
			if after[path] != text {
				t.Errorf("planning changed %s", path)
			}
		}
	}
}

func distrosOf(changes []wslChange) []string {
	var names []string
	for _, c := range changes {
		names = append(names, c.file.distro)
	}
	return names
}

func TestPlanInstall(t *testing.T) {
	// setHooks gives settings.json the hooks that o's Blip adds once installed.
	setHooks := func(t *testing.T, o Options) {
		writeFile(t, o.Settings, mustAdd(t, userModel, HookCommand(filepath.Join(o.DataDir, "blip.exe"))))
	}
	older := strings.Replace(mustAdd(t, userModel, cmd), "SessionEnd", "Renamed", 1)
	tests := []struct {
		name                  string
		setUp                 func(t *testing.T, o *Options)
		copies                []string
		newer, hooks, updates bool
		backup                bool
		distros               []string
		nothing               bool
		question              string
	}{
		{name: "first install, in place", setUp: func(*testing.T, *Options) {},
			hooks: true, question: "Install Blip?"},
		{name: "from a download", setUp: func(t *testing.T, o *Options) {
			unzipped(t, o, "v1")
			writeFile(t, o.Settings, userModel)
		}, copies: Programs, hooks: true, backup: true, question: "Install Blip?"},
		{name: "one program is newer", setUp: func(t *testing.T, o *Options) {
			unzipped(t, o, "v1")
			writeFile(t, filepath.Join(o.DataDir, "blip.exe"), "blip.exe v1")
			writeFile(t, filepath.Join(o.DataDir, "blip-tray.exe"), "old")
			setHooks(t, *o)
		}, copies: []string{"blip-tray.exe"}, newer: true, updates: true, backup: true, question: "Update Blip?"},
		{name: "older hooks", setUp: func(t *testing.T, o *Options) { writeFile(t, o.Settings, older) },
			hooks: true, updates: true, backup: true, question: "Update Blip?"},
		{name: "up to date", setUp: func(t *testing.T, o *Options) {
			setHooks(t, *o)
			done := distroWith(userModel)
			added, err := addHooksTo([]byte(userModel), wslEnv, wslHookArgs("/mnt/c"+filepath.ToSlash(o.BlipExe[2:]), "Ubuntu"))
			if err != nil {
				t.Fatal(err)
			}
			done.files[wslSettings] = string(added)
			o.WSL = fakeWSL(map[string]*fakeDistro{"Ubuntu": done})
		}, updates: true, backup: true, nothing: true, question: "Update Blip?"},
		{name: "only WSL", setUp: func(t *testing.T, o *Options) {
			setHooks(t, *o)
			o.WSL = fakeWSL(map[string]*fakeDistro{"Debian": distroWith(userModel), "Empty": {noClaude: true},
				"Gone": {broken: errors.New("the disk is missing")}, "Ubuntu": {files: map[string]string{}}})
		}, updates: true, backup: true, distros: []string{"Debian", "Ubuntu"}, question: "Update Blip?"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o, s := planOptions(t)
			tt.setUp(t, &o)
			check := checkUnchanged(t, s)
			var said reports
			p, err := planInstall(o, said.add)
			if err != nil {
				t.Fatal(err)
			}
			check()
			if !slices.Equal(p.copies, tt.copies) || p.newer != tt.newer {
				t.Errorf("copies %q, newer %v; want %q, %v", p.copies, p.newer, tt.copies, tt.newer)
			}
			if p.changeHooks != tt.hooks || p.updating != tt.updates {
				t.Errorf("changes hooks %v, updating %v; want %v, %v", p.changeHooks, p.updating, tt.hooks, tt.updates)
			}
			wantBackup := ""
			if tt.backup {
				wantBackup = BackupPath(o.Settings, o.Now)
			}
			if p.backup != wantBackup {
				t.Errorf("backup %q, want %q", p.backup, wantBackup)
			}
			if got := distrosOf(p.inWSL); !slices.Equal(got, tt.distros) {
				t.Errorf("distros %q, want %q", got, tt.distros)
			}
			if p.nothing() != tt.nothing || p.question() != tt.question {
				t.Errorf("nothing to do %v, question %q; want %v, %q", p.nothing(), p.question(), tt.nothing, tt.question)
			}
			if err := p.apply(said.add); err != nil {
				t.Errorf("apply: %v", err)
			}
			checkReports(t, said)
		})
	}
}

func TestPlanInstallFails(t *testing.T) {
	o, s := planOptions(t)
	writeFile(t, o.Settings, `{"model": `)
	check := checkUnchanged(t, s)
	if _, err := planInstall(o, func(string) {}); err == nil || !strings.Contains(err.Error(), "nothing was changed") {
		t.Errorf("got %v", err)
	}
	check()
}

func TestPlanUninstall(t *testing.T) {
	installed := mustAdd(t, userModel, cmd)
	tests := []struct {
		name            string
		settings        string // "" for no file
		noFolder        bool
		hooks, broken   bool
		linesToDelete   bool
		everythingInReg bool
	}{
		{name: "installed", settings: installed, hooks: true, everythingInReg: true},
		{name: "no hooks", settings: userModel},
		{name: "nothing there", noFolder: true},
		{name: "broken, with hooks", settings: installed + "}", broken: true, linesToDelete: true},
		{name: "broken, without", settings: userModel + "}", broken: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o, s := planOptions(t)
			if tt.settings != "" {
				writeFile(t, o.Settings, tt.settings)
			}
			if !tt.noFolder {
				writeFile(t, filepath.Join(o.DataDir, "sessions", "x.json"), "{}")
			}
			s.startup, s.saved, s.apps = tt.everythingInReg, tt.everythingInReg, tt.everythingInReg
			o.WSL = fakeWSL(map[string]*fakeDistro{"Debian": distroWith(userModel), "Ubuntu": distroWith(installed)})
			check := checkUnchanged(t, s)
			var said reports
			p := planUninstall(o, said.add)
			check()
			if p.hasHooks != tt.hooks || (p.broken != nil) != tt.broken || p.blipsLines != tt.linesToDelete || p.readErr != nil {
				t.Errorf("hooks %v, broken %v, lines to delete %v, unreadable %v", p.hasHooks, p.broken, p.blipsLines, p.readErr)
			}
			if p.deleteFolder == tt.noFolder {
				t.Errorf("deletes the folder: %v", p.deleteFolder)
			}
			if p.startEntry != tt.everythingInReg || p.savedSettings != tt.everythingInReg || p.listed != tt.everythingInReg {
				t.Errorf("registry: %v %v %v", p.startEntry, p.savedSettings, p.listed)
			}
			if got := distrosOf(p.inWSL); !slices.Equal(got, []string{"Ubuntu"}) {
				t.Errorf("distros %q", got)
			}
			if err := p.apply(said.add); (err != nil) != tt.linesToDelete {
				t.Errorf("apply: %v", err)
			}
			checkReports(t, said)
		})
	}
}

// checkReports fails unless each report is a whole message: a window shows them
// one by one.
func checkReports(t *testing.T, said reports) {
	t.Helper()
	if len(said) == 0 {
		t.Error("nothing was reported")
	}
	for _, text := range said {
		if !strings.HasSuffix(text, "\n") {
			t.Errorf("reported part of a message: %q", text)
		}
	}
}
