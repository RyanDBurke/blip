package setup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// fakeDistro stands in for a WSL distro in which Claude Code is set up.
type fakeDistro struct {
	files     map[string]string // by path
	noClaude  bool
	noInterop bool
	folder    string // the settings folder's Windows path
	version   string
	broken    error // every script fails with it
	cantWrite error // only writeScript does
}

const wslSettings = "/home/ann/.claude/settings.json"

// fakeWSL answers Blip's scripts from distros.
func fakeWSL(distros map[string]*fakeDistro) *WSL {
	return &WSL{
		Distros: func() []string {
			var names []string
			for name := range distros {
				names = append(names, name)
			}
			slices.Sort(names)
			return names
		},
		Run: func(name, script string, stdin []byte, args ...string) ([]byte, error) {
			d := distros[name]
			if d.broken != nil {
				return nil, d.broken
			}
			show := func(path string) string {
				if data, ok := d.files[path]; ok {
					return "yes\n" + data
				}
				return "no\n"
			}
			switch script {
			case lookScript:
				if d.noClaude {
					return nil, nil
				}
				interop := "yes"
				if d.noInterop {
					interop = "no"
				}
				blip := "/mnt/c" + strings.ReplaceAll(args[0][2:], `\`, "/")
				return []byte(strings.Join([]string{wslSettings, d.folder, blip, interop, d.version, show(wslSettings)}, "\n")), nil
			case readScript:
				return []byte(show(args[0])), nil
			case writeScript:
				if d.cantWrite != nil {
					return nil, d.cantWrite
				}
				d.files[args[0]] = string(stdin)
				return nil, nil
			case backupScript:
				path := args[0] + ".bak"
				if _, ok := d.files[path]; ok {
					path = args[0] + "-2.bak"
				}
				d.files[path] = string(stdin)
				return []byte(path + "\n"), nil
			}
			return nil, fmt.Errorf("unknown script %q", script)
		},
	}
}

func distroWith(settings string) *fakeDistro {
	return &fakeDistro{files: map[string]string{wslSettings: settings}, version: "2.1.355 (Claude Code)",
		folder: `\\wsl.localhost\Ubuntu\home\ann\.claude`}
}

// checkHooks fails unless settings has all of Blip's hooks, or (want false) none.
func checkHooks(t *testing.T, where, settings string, want bool) {
	t.Helper()
	n := len(blipCount(t, settings))
	if want && n != len(Hooks) || !want && n != 0 {
		t.Errorf("%s: Blip's hooks on %d events, want them: %v\n%s", where, n, want, settings)
	}
}

func TestMayHaveClaude(t *testing.T) {
	tests := []struct {
		name           string
		version, state uint64
		want           bool
	}{
		{"Ubuntu", 2, 1, true},
		{"Ubuntu-24.04", 2, 1, true},
		{"Old", 1, 1, false},        // WSL 1
		{"Installing", 2, 3, false}, // not ready
		{"docker-desktop", 2, 1, false},
		{"docker-desktop-data", 2, 1, false},
		{"rancher-desktop", 2, 1, false},
		{"podman-machine-default", 2, 1, false},
		{"", 2, 1, false},
	}
	for _, tt := range tests {
		if got := mayHaveClaude(tt.name, tt.version, tt.state); got != tt.want {
			t.Errorf("%q version %d state %d: %v, want %v", tt.name, tt.version, tt.state, got, tt.want)
		}
	}
}

func TestIsWSLHook(t *testing.T) {
	const blip = "/mnt/c/Users/Ann Lee/AppData/Local/Blip/blip.exe"
	tests := []struct {
		name    string
		command string
		args    []string
		want    bool
	}{
		{"Blip's", wslEnv, wslHookArgs(blip, "Ubuntu"), true},
		{"another folder and distro", wslEnv, wslHookArgs("/c/x/blip.exe", "Debian"), true},
		{"before #131", wslEnv, []string{"WSLENV=CLAUDE_CODE_ENTRYPOINT", blip, "hook", "--wsl", "Ubuntu"}, true},
		{"another variable list", wslEnv, []string{"WSLENV=PATH", blip, "hook", "--wsl", "Ubuntu"}, false},
		{"another program", wslEnv, wslHookArgs("/mnt/c/x/other.exe", "Ubuntu"), false},
		{"the user's own env hook", wslEnv, []string{"node", "check.js"}, false},
		{"no arguments", wslEnv, nil, false},
		{"another command", "/usr/bin/nice", wslHookArgs(blip, "Ubuntu"), false},
	}
	for _, tt := range tests {
		if got := isBlipHook(tt.command, tt.args); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

// Hooks from before #131 pass on one variable less. Install replaces them, rather
// than run Blip twice for each event, and uninstall removes them.
func TestOldWSLHooks(t *testing.T) {
	original := mustNormalize(t, `{"model":"opus"}`)
	for _, uninstall := range []bool{false, true} {
		ubuntu := distroWith(original)
		o, out := testOptions(t, "y\n")
		o.WSL = fakeWSL(map[string]*fakeDistro{"Ubuntu": ubuntu})
		if err := Install(o); err != nil {
			t.Fatal(err)
		}
		current := ubuntu.files[wslSettings]
		old := strings.ReplaceAll(current, wslPassOn, wslPassOnOld)
		if old == current {
			t.Fatal("the hooks don't pass on any variables")
		}
		ubuntu.files[wslSettings] = old

		out.Reset()
		o.In = strings.NewReader("y\n")
		o.Now = o.Now.Add(time.Minute)
		run, want := Install, current
		if uninstall {
			run, want = Uninstall, original
		}
		if err := run(o); err != nil {
			t.Fatalf("uninstall %v: %v\n%s", uninstall, err, out)
		}
		if got := ubuntu.files[wslSettings]; got != want {
			t.Errorf("uninstall %v: got\n%s\nwant\n%s", uninstall, got, want)
		}
	}
}

func TestWSLRoundTrip(t *testing.T) {
	original := mustNormalize(t, `{"model":"opus","hooks":{"Stop":[{"hooks":[{"type":"command","command":"/usr/bin/env","args":["node","x.js"]}]}]}}`)
	ubuntu, none := distroWith(original), distroWith("")
	none.noClaude = true
	wsl := fakeWSL(map[string]*fakeDistro{"Ubuntu": ubuntu, "Empty": none})

	// Answering no changes nothing, but the question named the file.
	o, out := testOptions(t, "n\n")
	o.WSL = wsl
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	if ubuntu.files[wslSettings] != original || len(ubuntu.files) != 1 {
		t.Errorf("answering no changed WSL: %v", ubuntu.files)
	}
	summary, _, _ := strings.Cut(out.String(), "[y/N]")
	for _, want := range []string{wslSettings + " in Ubuntu", wslSettings + ".blip-20261216-030405.bak"} {
		if !strings.Contains(summary, want) {
			t.Errorf("the summary doesn't mention %q:\n%s", want, summary)
		}
	}
	if strings.Contains(summary, "in Empty") {
		t.Errorf("the summary has a distro without Claude Code:\n%s", summary)
	}

	// Installing adds the hooks, in the form WSL needs, and backs up first.
	o.In = strings.NewReader("y\n")
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	added := ubuntu.files[wslSettings]
	checkHooks(t, "WSL", added, true)
	blip := "/mnt/c" + filepath.ToSlash(o.BlipExe[2:])
	for _, want := range []string{`"command": "/usr/bin/env"`, `"WSLENV=CLAUDE_CODE_ENTRYPOINT:CLAUDE_CODE_HOST_SESSION_ID"`, `"` + blip + `"`, `"--wsl"`, `"Ubuntu"`} {
		if strings.Count(added, want) < len(Hooks) {
			t.Errorf("hooks without %s:\n%s", want, added)
		}
	}
	if got := ubuntu.files[wslSettings+".blip-20261216-030405.bak"]; got != original {
		t.Errorf("backup: %q", got)
	}
	windowsSettings, _ := os.ReadFile(o.Settings)
	checkHooks(t, "Windows", string(windowsSettings), true)
	if strings.Contains(string(windowsSettings), "--wsl") {
		t.Error("WSL's hooks were added on Windows")
	}

	// Again: nothing to do, in WSL either.
	out.Reset()
	o.In = strings.NewReader("")
	if err := Install(o); err != nil || !strings.Contains(out.String(), "Nothing to do") {
		t.Errorf("second install: %v\n%s", err, out)
	}

	// Uninstall gives back the original.
	out.Reset()
	o.In = strings.NewReader("y\n")
	o.Now = o.Now.Add(time.Minute)
	if err := Uninstall(o); err != nil {
		t.Fatal(err)
	}
	if got := ubuntu.files[wslSettings]; got != original {
		t.Errorf("uninstall didn't restore the file:\n%s", got)
	}
	if summary, _, _ := strings.Cut(out.String(), "[y/N]"); !strings.Contains(summary, "remove its hooks from "+wslSettings+" in Ubuntu") {
		t.Errorf("uninstall's summary:\n%s", summary)
	}
}

// Claude Code was set up in a distro after Blip: installing again adds only that.
func TestInstallAddsNewDistro(t *testing.T) {
	o, out := testOptions(t, "")
	o.Yes = true
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(o.Settings)

	d := &fakeDistro{files: map[string]string{}} // no settings.json yet
	o.WSL, o.Yes, o.In = fakeWSL(map[string]*fakeDistro{"Ubuntu": d}), false, strings.NewReader("y\n")
	out.Reset()
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	checkHooks(t, "WSL", d.files[wslSettings], true)
	if !strings.Contains(out.String(), "Update Blip?") || !strings.Contains(out.String(), "it will be created") ||
		strings.Contains(out.String(), "\n\n\n") {
		t.Errorf("output:\n%s", out)
	}
	if after, _ := os.ReadFile(o.Settings); string(after) != string(before) {
		t.Error("the Windows settings changed too")
	}
}

// Whatever is wrong in WSL, Blip is installed on Windows, and says what it is.
func TestInstallWhenWSLCannot(t *testing.T) {
	const settings = `{"model": "opus"}`
	tests := []struct {
		name  string
		spoil func(o Options, d *fakeDistro)
		says  string
	}{
		{"distro doesn't start", func(_ Options, d *fakeDistro) { d.broken = errors.New("the disk is missing") }, "the disk is missing"},
		{"no interop", func(_ Options, d *fakeDistro) { d.noInterop = true }, "/etc/wsl.conf"},
		{"broken settings", func(_ Options, d *fakeDistro) { d.files[wslSettings] = `{"model": ` }, "can't be read"},
		{"shares the Windows file", func(o Options, d *fakeDistro) { d.folder = filepath.Dir(o.Settings) }, "same settings file"},
		{"write fails", func(_ Options, d *fakeDistro) { d.cantWrite = errors.New("disk full") }, "disk full"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o, out := testOptions(t, "")
			o.Yes = true
			d := distroWith(settings)
			tt.spoil(o, d)
			before := d.files[wslSettings]
			o.WSL = fakeWSL(map[string]*fakeDistro{"Ubuntu": d})
			if err := Install(o); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), tt.says) {
				t.Errorf("doesn't say %q:\n%s", tt.says, out)
			}
			if d.files[wslSettings] != before {
				t.Errorf("WSL's settings changed:\n%s", d.files[wslSettings])
			}
			data, _ := os.ReadFile(o.Settings)
			checkHooks(t, "Windows", string(data), true)
		})
	}
}

func TestOldClaudeInWSL(t *testing.T) {
	o, out := testOptions(t, "")
	o.Yes = true
	d := distroWith("{}")
	d.version = "2.1.220 (Claude Code)"
	o.WSL = fakeWSL(map[string]*fakeDistro{"Ubuntu": d})
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Ubuntu has Claude Code 2.1.220") {
		t.Errorf("no note about the version:\n%s", out)
	}
	checkHooks(t, "WSL", d.files[wslSettings], true)
}

// A change saved in WSL while the question is open isn't lost.
func TestWSLEditDuringQuestion(t *testing.T) {
	o, out := testOptions(t, "")
	d := distroWith(`{"model": "opus"}`)
	o.WSL = fakeWSL(map[string]*fakeDistro{"Ubuntu": d})
	o.In = readerFunc(func(p []byte) (int, error) {
		d.files[wslSettings] = `{"model": "opus", "theme": "dark"}`
		return copy(p, "y\n"), nil
	})
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	checkHooks(t, "WSL", d.files[wslSettings], true)
	if !strings.Contains(d.files[wslSettings], `"theme": "dark"`) || !strings.Contains(out.String(), "in Ubuntu changed while you were answering") {
		t.Errorf("lost the edit, or didn't say so:\n%s\n%s", d.files[wslSettings], out)
	}
}

type readerFunc func(p []byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

// Uninstall does everything else first, then says which file still has hooks. A
// distro that's gone doesn't make it fail.
func TestUninstallWhenWSLCannot(t *testing.T) {
	brokenHooks := "{\"hooks\": {\"Stop\": [{\"hooks\": [{\n  \"command\": \"/usr/bin/env\",\n  \"args\": [\n" +
		"    \"WSLENV=CLAUDE_CODE_ENTRYPOINT\",\n    \"/mnt/c/Users/x/AppData/Local/Blip/blip.exe\",\n    \"hook\"\n"
	tests := []struct {
		name  string
		spoil func(d *fakeDistro)
		says  string // in the error; "" for none
	}{
		{"distro doesn't start", func(d *fakeDistro) { d.broken = errors.New("the disk is missing") }, ""},
		{"write fails", func(d *fakeDistro) { d.cantWrite = errors.New("disk full") }, "still has Blip's hooks"},
		{"broken, with Blip's hooks", func(d *fakeDistro) { d.files[wslSettings] = brokenHooks }, "Delete line 5 by hand"},
		{"broken, without them", func(d *fakeDistro) { d.files[wslSettings] = `{"model": ` }, ""},
		{"no Claude Code", func(d *fakeDistro) { d.noClaude = true }, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o, out := testOptions(t, "")
			o.Yes = true
			d := distroWith(`{"model": "opus"}`)
			o.WSL = fakeWSL(map[string]*fakeDistro{"Ubuntu": d})
			if err := Install(o); err != nil {
				t.Fatal(err)
			}
			tt.spoil(d)
			out.Reset()
			err := Uninstall(o)
			if tt.says == "" && err != nil || tt.says != "" && (err == nil || !strings.Contains(err.Error(), tt.says)) {
				t.Errorf("got %v, want %q", err, tt.says)
			}
			if noted := strings.Contains(out.String(), "Couldn't look for Blip's hooks in Ubuntu"); noted != (d.broken != nil) {
				t.Errorf("says it couldn't look: %v\n%s", noted, out)
			}
			data, _ := os.ReadFile(o.Settings)
			checkHooks(t, "Windows", string(data), false)
		})
	}
}

// The scripts themselves, in a real distro named by BLIP_TEST_DISTRO. They only
// touch a temporary folder there, which stands in for the user's home.
func TestScriptsInWSL(t *testing.T) {
	distro := os.Getenv("BLIP_TEST_DISTRO")
	if distro == "" {
		t.Skip("set BLIP_TEST_DISTRO to a WSL distro's name to run this")
	}
	run := func(script string, args ...string) string {
		t.Helper()
		out, err := runInDistro(distro, script, nil, args...)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	home := run(`mktemp -d`)
	defer run(`rm -rf "$1"`, home)
	wsl := &WSL{Run: func(distro, script string, stdin []byte, args ...string) ([]byte, error) {
		return runInDistro(distro, "HOME='"+home+"'\n"+script, stdin, args...)
	}}
	const blipExe = `C:\Users\Ann Lee & Co\Blip\blip.exe` // needn't exist

	if c, err := wsl.lookIn(distro, blipExe); c != nil || err != nil {
		t.Errorf("no Claude Code: got %+v, %v", c, err)
	}
	run(`mkdir -p "$1/.claude" "$1/dotfiles"`, home)
	c, err := wsl.lookIn(distro, blipExe)
	if err != nil || c == nil {
		t.Fatalf("Claude Code not found: %v", err)
	}
	if c.exists || !c.interop || !strings.HasSuffix(c.blip, "/Users/Ann Lee & Co/Blip/blip.exe") ||
		!strings.HasPrefix(c.folder, `\\wsl`) || c.file.path != home+"/.claude/settings.json" {
		t.Errorf("without a settings file: %+v", c)
	}

	// A new file, then one behind a link that only its owner can read.
	if err := c.file.write([]byte("{}\n")); err != nil {
		t.Fatal(err)
	}
	if data, exists, err := c.file.read(); string(data) != "{}\n" || !exists || err != nil {
		t.Errorf("read back %q, %v, %v", data, exists, err)
	}
	run(`cd "$1" && mv .claude/settings.json dotfiles/s.json && chmod 640 dotfiles/s.json && ln -s ../dotfiles/s.json .claude/settings.json`, home)
	big := []byte(`{"theme":"dark é","x":"` + strings.Repeat("a", 200_000) + `"}`) // no line break at the end
	if err := c.file.write(big); err != nil {
		t.Fatal(err)
	}
	if data, _, err := c.file.read(); string(data) != string(big) || err != nil {
		t.Errorf("read back %d bytes, %v, want %d", len(data), err, len(big))
	}
	if got := run(`cd "$1" && stat -c '%a %F' dotfiles/s.json .claude/settings.json && ls -A .claude dotfiles`, home); got !=
		"640 regular file\n777 symbolic link\n.claude:\nsettings.json\n\ndotfiles:\ns.json" {
		t.Errorf("after writing through a link:\n%s", got)
	}

	// A write that's cut off leaves the old file.
	if _, err := wsl.Run(distro, writeScript, []byte("{"), c.file.path, "2"); err == nil || !strings.Contains(err.Error(), "only part") {
		t.Errorf("half a file: %v", err)
	}
	if data, _, _ := c.file.read(); string(data) != string(big) {
		t.Errorf("half a file replaced the old one: %d bytes left", len(data))
	}

	// Backups never overwrite each other.
	now := time.Date(2026, 12, 16, 3, 4, 5, 0, time.UTC)
	base := c.file.path + ".blip-20261216-030405"
	for i, want := range []string{base + ".bak", base + "-2.bak", base + "-3.bak"} {
		if got, err := c.file.backUp(now, []byte{byte('a' + i)}); got != want || err != nil {
			t.Errorf("backup %d: %q, %v, want %q", i+1, got, err, want)
		}
	}
	if got := run(`cat "$1.bak" "$1-2.bak" "$1-3.bak"`, base); got != "abc" {
		t.Errorf("backups hold %q", got)
	}

	// Linked to a folder on Windows, it's seen as the same file.
	shared := filepath.Join(t.TempDir(), ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(shared), 0o755); err != nil {
		t.Fatal(err)
	}
	run(`rm -r "$1/.claude" && ln -s "$(wslpath -u "$2")" "$1/.claude"`, home, longPath(t, filepath.Dir(shared)))
	c, err = wsl.lookIn(distro, blipExe)
	if err != nil || c == nil || !c.sharesFile(shared) {
		t.Errorf("shared folder not seen: %+v, %v", c, err)
	}

	if _, err := runInDistro("no such distro", "true", nil); err == nil || !strings.Contains(err.Error(), "no distribution") {
		t.Errorf("missing distro: %v", err)
	}
}

// longPath undoes the short names (RUNNER~1) TEMP can have.
func longPath(t *testing.T, path string) string {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]uint16, 1024)
	if n, err := windows.GetLongPathName(p, &buf[0], uint32(len(buf))); err != nil || int(n) > len(buf) {
		t.Fatal(err)
	}
	return windows.UTF16ToString(buf)
}
