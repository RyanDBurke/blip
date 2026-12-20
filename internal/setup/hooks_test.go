package setup

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

const cmd = "C:/Users/someone/AppData/Local/Blip/blip.exe hook"

// A made-up settings file with the user's own settings and hooks.
const userSettings = `{
  "model": "opus",
  "permissions": {"allow": ["Bash(git status)"]},
  "hooks": {
    "Stop": [
      {"hooks": [{"type": "command", "command": "notify-send done && echo <ok>"}]}
    ],
    "PreCompact": [
      {"matcher": "", "hooks": [{"type": "command", "command": "my-tool compact"}]}
    ]
  },
  "theme": "dark"
}
`

func mustAdd(t *testing.T, settings, command string) string {
	t.Helper()
	out, err := AddHooks([]byte(settings), command)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func mustRemove(t *testing.T, settings string) string {
	t.Helper()
	out, err := RemoveHooks([]byte(settings))
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func mustNormalize(t *testing.T, settings string) string {
	t.Helper()
	out, err := Normalize([]byte(settings))
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// blipCount counts Blip's hook commands per event.
func blipCount(t *testing.T, settings string) map[string]int {
	t.Helper()
	var s struct {
		Hooks map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(settings), &s); err != nil {
		t.Fatal(err)
	}
	n := map[string]int{}
	for event, groups := range s.Hooks {
		for _, g := range groups {
			for _, h := range g.Hooks {
				if isBlipCommand(h.Command) {
					n[event]++
				}
			}
		}
	}
	return n
}

func TestAddHooksEmpty(t *testing.T) {
	out := mustAdd(t, "", cmd)
	n := blipCount(t, out)
	if len(n) != len(Hooks) {
		t.Fatalf("events with Blip hooks: %v", n)
	}
	for _, h := range Hooks {
		if n[h.Event] != 1 {
			t.Errorf("%s: %d Blip hooks, want 1", h.Event, n[h.Event])
		}
	}
	if !strings.Contains(out, `"matcher": "AskUserQuestion|ExitPlanMode"`) {
		t.Error("PreToolUse matcher missing")
	}
	if !strings.HasSuffix(out, "}\n") || !strings.HasPrefix(out, "{\n  \"hooks\": {") {
		t.Errorf("unexpected formatting:\n%s", out)
	}
}

func TestAddHooksKeepsUserSettings(t *testing.T) {
	out := mustAdd(t, userSettings, cmd)

	// Top-level keys keep their order; nothing is escaped.
	order := []string{`"model"`, `"permissions"`, `"hooks"`, `"theme"`}
	last := -1
	for _, k := range order {
		i := strings.Index(out, k)
		if i < last {
			t.Errorf("key %s moved:\n%s", k, out)
		}
		last = i
	}
	if !strings.Contains(out, "notify-send done && echo <ok>") {
		t.Error("user's command changed or escaped")
	}
	if !strings.Contains(out, "my-tool compact") {
		t.Error("user's PreCompact hook lost")
	}

	// Adding twice changes nothing.
	if again := mustAdd(t, out, cmd); again != out {
		t.Errorf("second install changed the file:\n%s", again)
	}
	// Removing gives back the original settings.
	if back, want := mustRemove(t, out), mustNormalize(t, userSettings); back != want {
		t.Errorf("uninstall didn't restore the settings:\n%s\nwant:\n%s", back, want)
	}
}

func TestUserStopHookStaysFirst(t *testing.T) {
	out := mustAdd(t, userSettings, cmd)
	var s struct {
		Hooks map[string][]json.RawMessage `json:"hooks"`
	}
	json.Unmarshal([]byte(out), &s)
	if len(s.Hooks["Stop"]) != 2 || !strings.Contains(string(s.Hooks["Stop"][0]), "notify-send") {
		t.Errorf("Stop groups: %s", s.Hooks["Stop"])
	}
}

func TestReinstallFromNewFolder(t *testing.T) {
	old := mustAdd(t, userSettings, `"C:/Old Place/blip.exe" hook`)
	out := mustAdd(t, old, cmd)
	if strings.Contains(out, "Old Place") {
		t.Error("old Blip hooks left behind")
	}
	for event, n := range blipCount(t, out) {
		if n != 1 {
			t.Errorf("%s: %d Blip hooks", event, n)
		}
	}
}

// A group holding both a user's command and Blip's loses only Blip's.
func TestMixedGroup(t *testing.T) {
	settings := `{"hooks":{"Stop":[{"hooks":[
		{"type":"command","command":"mine"},
		{"type":"command","command":"` + cmd + `"}]}]}}`
	out := mustRemove(t, settings)
	if !strings.Contains(out, `"mine"`) || strings.Contains(out, "blip.exe") {
		t.Errorf("got:\n%s", out)
	}
}

func TestRemoveHooksDropsEmptySection(t *testing.T) {
	out := mustRemove(t, mustAdd(t, `{"model":"opus"}`, cmd))
	if out != "{\n  \"model\": \"opus\"\n}\n" {
		t.Errorf("got:\n%s", out)
	}
}

func TestBadSettings(t *testing.T) {
	bad := []string{`{"model":`, `[1,2]`, `{"hooks":[]}`, `{"hooks":{"Stop":{}}}`, `{} {}`,
		// Anything but whitespace after the object: Claude Code doesn't load
		// these, and Blip used to drop the extra text.
		`{}}`, `{} xyz`, `{},"b":2}`, `{"a":1} // c`}
	for _, s := range bad {
		if _, err := AddHooks([]byte(s), cmd); err == nil {
			t.Errorf("AddHooks(%s): no error", s)
		}
		if _, err := RemoveHooks([]byte(s)); err == nil && strings.HasPrefix(s, "{") {
			t.Errorf("RemoveHooks(%s): no error", s)
		}
	}
	if _, err := AddHooks([]byte("{\"model\":\"opus\"}\r\n\t \n"), cmd); err != nil {
		t.Errorf("whitespace after the object: %v", err)
	}
}

func TestBOM(t *testing.T) {
	const bom = "\xEF\xBB\xBF"
	added, err := AddHooks([]byte(bom+userSettings), cmd)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(added), bom) || len(blipCount(t, strings.TrimPrefix(string(added), bom))) != len(Hooks) {
		t.Errorf("AddHooks lost the BOM or the hooks:\n%q", added)
	}
	again, err := AddHooks(added, cmd)
	if err != nil || string(again) != string(added) {
		t.Errorf("adding twice changed the file: %v", err)
	}
	removed, err := RemoveHooks(added)
	if err != nil || string(removed) != bom+mustNormalize(t, userSettings) {
		t.Errorf("RemoveHooks: %v\n%q", err, removed)
	}
	if norm, err := Normalize(added); err != nil || string(norm) != string(added) {
		t.Errorf("Normalize changed a formatted BOM file: %v", err)
	}
}

func TestHookCommand(t *testing.T) {
	if got := HookCommand(`C:\Users\Ann\AppData\Local\Blip\blip.exe`); got != "C:/Users/Ann/AppData/Local/Blip/blip.exe hook" {
		t.Errorf("got %q", got)
	}
	if got := HookCommand(`C:\Users\Ann Lee\Blip\blip.exe`); got != `"C:/Users/Ann Lee/Blip/blip.exe" hook` {
		t.Errorf("got %q", got)
	}
}

func TestIsBlipCommand(t *testing.T) {
	yes := []string{cmd, `"C:/A B/blip.exe" hook`, `C:\x\BLIP.EXE hook`, "blip.exe hook"}
	no := []string{"notblip.exe hook", "C:/x/blip.exe install", "echo blip.exe hook later", ""}
	for _, c := range yes {
		if !isBlipCommand(c) {
			t.Errorf("%q should be Blip's", c)
		}
	}
	for _, c := range no {
		if isBlipCommand(c) {
			t.Errorf("%q isn't Blip's", c)
		}
	}
}

func TestSettingsPath(t *testing.T) {
	failed := errors.New("no profile")
	tests := []struct {
		name    string
		config  string // CLAUDE_CONFIG_DIR
		profile string // USERPROFILE
		windows string // what Windows answers
		err     error  // or how it fails
		want    string
		errHas  string
	}{
		{name: "CLAUDE_CONFIG_DIR wins", config: `D:\claude`, profile: `C:\Users\me`, want: `D:\claude\settings.json`},
		{name: "CLAUDE_CONFIG_DIR is enough", config: `D:\claude`, err: failed, want: `D:\claude\settings.json`},
		{name: "USERPROFILE", profile: `C:\Users\me`, err: failed, want: `C:\Users\me\.claude\settings.json`},
		{name: "missing", windows: `C:\Users\me`, want: `C:\Users\me\.claude\settings.json`},
		{name: "relative", profile: `rel`, windows: `C:\Users\me`, want: `C:\Users\me\.claude\settings.json`},
		{name: "missing, Windows fails", err: failed, errHas: "USERPROFILE environment variable isn't set"},
		{name: "relative, Windows fails", profile: `rel`, err: failed, errHas: `is "rel", which isn't a full path`},
		{name: "Windows answers a relative path", windows: `rel`, errHas: `it answered "rel"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := settingsPath(tt.config, tt.profile, func() (string, error) { return tt.windows, tt.err })
			if got != tt.want {
				t.Errorf("settingsPath = %q, want %q", got, tt.want)
			}
			if tt.errHas == "" && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			if tt.errHas != "" && (err == nil || !strings.Contains(err.Error(), tt.errHas)) {
				t.Errorf("error = %v, want it to contain %q", err, tt.errHas)
			}
		})
	}
}

// Windows really does know the profile folder without the variable.
func TestSettingsPathAsksWindows(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("USERPROFILE", "")
	if got, err := SettingsPath(); err != nil || !filepath.IsAbs(got) {
		t.Errorf("SettingsPath() = %q, %v, want a full path", got, err)
	}
}
