package setup

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

const cmd = "C:/Users/someone/AppData/Local/Blip/blip.exe"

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
				Command string   `json:"command"`
				Args    []string `json:"args"`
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
				if isBlipHook(h.Command, h.Args) {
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
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		t.Fatal(err)
	}
	if len(s.Hooks["Stop"]) != 2 || !strings.Contains(string(s.Hooks["Stop"][0]), "notify-send") {
		t.Errorf("Stop groups: %s", s.Hooks["Stop"])
	}
}

func TestReinstallFromNewFolder(t *testing.T) {
	old := mustAdd(t, userSettings, "C:/Old Place/blip.exe")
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
		{"type":"command","command":"` + cmd + `","args":["hook"]}]}]}}`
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

// Every folder name Windows allows has to work, whatever a shell would make
// of it: the path goes into settings.json as it is, with "hook" on its own.
func TestHooksForAnyUserName(t *testing.T) {
	names := []string{"Ann", "Ann Lee", "A&B", "O'Neil", "Ann(PC)", "A$B", "A`B", "100%", "A^B!",
		"A;B#{C}", "Zoë", "李", "Zoë O'Neil & Co (PC) $x"}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			command := HookCommand(`C:\Users\` + name + `\AppData\Local\Blip\blip.exe`)
			want := "C:/Users/" + name + "/AppData/Local/Blip/blip.exe"
			out := mustAdd(t, userSettings, command)

			var s struct {
				Hooks map[string][]struct {
					Hooks []struct {
						Command string   `json:"command"`
						Args    []string `json:"args"`
					} `json:"hooks"`
				} `json:"hooks"`
			}
			if err := json.Unmarshal([]byte(out), &s); err != nil {
				t.Fatal(err)
			}
			for _, h := range Hooks {
				groups := s.Hooks[h.Event]
				if len(groups) == 0 {
					t.Fatalf("%s: no hooks", h.Event)
				}
				got := groups[len(groups)-1].Hooks[0] // Blip's is added last
				if got.Command != want || !slices.Equal(got.Args, []string{"hook"}) {
					t.Errorf("%s runs %q %q, want %q [hook]", h.Event, got.Command, got.Args, want)
				}
			}

			if again := mustAdd(t, out, command); again != out {
				t.Errorf("second install changed the file:\n%s", again)
			}
			if back := mustRemove(t, out); back != mustNormalize(t, userSettings) {
				t.Errorf("uninstall didn't restore the settings:\n%s", back)
			}
		})
	}
}

func TestIsBlipHook(t *testing.T) {
	hook := []string{"hook"}
	tests := []struct {
		command string
		args    []string
		want    bool
	}{
		{cmd, hook, true},
		{"C:/A B/blip.exe", hook, true},
		{`C:\x\BLIP.EXE`, hook, true},
		{"blip.exe", hook, true},
		{"C:/x/notblip.exe", hook, false},
		{"C:/x/blip.exe", nil, false},
		{"C:/x/blip.exe", []string{"install"}, false},
		{"C:/x/blip.exe", []string{"hook", "more"}, false},
		{"C:/x/blip.exe hook", nil, false}, // from before "args" (#36)
		{"", hook, false},
	}
	for _, tt := range tests {
		if got := isBlipHook(tt.command, tt.args); got != tt.want {
			t.Errorf("isBlipHook(%q, %q) = %v, want %v", tt.command, tt.args, got, tt.want)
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

// Only the prompt's hook runs in the background: if Claude Code waited for it,
// Esc pressed meanwhile would go unreported.
func TestOnlyPromptHookIsAsync(t *testing.T) {
	var s struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Async *bool `json:"async"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(mustAdd(t, "", cmd)), &s); err != nil {
		t.Fatal(err)
	}
	for event, groups := range s.Hooks {
		async := groups[0].Hooks[0].Async
		if event == "UserPromptSubmit" {
			if async == nil || !*async {
				t.Error("UserPromptSubmit isn't async")
			}
		} else if async != nil {
			t.Errorf("%s has async", event)
		}
	}
}

// Blip 0.6.1's hooks (no async, two events fewer) are replaced, not added to.
func TestUpdateFrom061(t *testing.T) {
	all := Hooks
	defer func() { Hooks = all }()
	Hooks = nil
	for _, h := range all {
		if h.Event != "PostToolUseFailure" && h.Event != "StopFailure" {
			Hooks = append(Hooks, Hook{Event: h.Event, Matcher: h.Matcher})
		}
	}
	old := mustAdd(t, userSettings, cmd)
	Hooks = all

	updated := mustAdd(t, old, cmd)
	if n := blipCount(t, updated); len(n) != len(Hooks) || n["UserPromptSubmit"] != 1 || n["StopFailure"] != 1 {
		t.Errorf("Blip hooks per event: %v", n)
	}
	if strings.Count(updated, `"async": true`) != 1 {
		t.Errorf("want one async hook:\n%s", updated)
	}
	if again := mustAdd(t, updated, cmd); again != updated {
		t.Error("a second install changed the file")
	}
	if back, want := mustRemove(t, updated), mustNormalize(t, userSettings); back != want {
		t.Errorf("uninstall didn't restore the settings:\n%s", back)
	}
}

// Another program, such as an editor or a virus scanner, may have the file open
// for a moment.
func TestWriteSettingsInUse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	writeFile(t, path, "old")
	time.AfterFunc(100*time.Millisecond, hold(t, path, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE))
	if err := WriteSettings(path, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); got != "new" {
		t.Errorf("the file has %q, want %q", got, "new")
	}
}
