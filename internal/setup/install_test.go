package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testOptions(t *testing.T, answer string) (Options, *strings.Builder) {
	t.Helper()
	dir := t.TempDir()
	out := &strings.Builder{}
	return Options{
		Settings: filepath.Join(dir, ".claude", "settings.json"),
		BlipExe:  filepath.Join(dir, "Blip", "blip.exe"),
		DataDir:  filepath.Join(dir, "Blip"),
		In:       strings.NewReader(answer),
		Out:      out,
		Now:      time.Date(2026, 12, 16, 3, 4, 5, 0, time.UTC),
	}, out
}

func TestInstallAskFirst(t *testing.T) {
	o, out := testOptions(t, "n\n")
	// Issue #58: setup errors are ignored in this file
	os.MkdirAll(filepath.Dir(o.Settings), 0o755)
	os.WriteFile(o.Settings, []byte(userSettings), 0o644)

	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(o.Settings)
	if string(got) != userSettings || !strings.Contains(out.String(), "Nothing was changed") {
		t.Errorf("answering no changed something:\n%s", out)
	}
	for _, want := range []string{o.Settings, "settings.json.blip-20261216-030405.bak", "PreToolUse", "AskUserQuestion, ExitPlanMode", "[y/N]"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("summary doesn't mention %q:\n%s", want, out)
		}
	}
}

func TestInstallUninstallRoundTrip(t *testing.T) {
	o, out := testOptions(t, "y\n")
	os.MkdirAll(filepath.Dir(o.Settings), 0o755)
	original := mustNormalize(t, userSettings) // already in Claude Code's format
	os.WriteFile(o.Settings, []byte(original), 0o644)

	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	installed, _ := os.ReadFile(o.Settings)
	if len(blipCount(t, string(installed))) != len(Hooks) {
		t.Fatalf("hooks not added:\n%s", installed)
	}
	backup, err := os.ReadFile(BackupPath(o.Settings, o.Now))
	if err != nil || string(backup) != original {
		t.Errorf("backup missing or wrong: %v", err)
	}
	if !strings.Contains(out.String(), "Nothing else in the file changes") {
		t.Errorf("summary:\n%s", out)
	}

	// Installing again: nothing to do, no question asked.
	o2, out2 := testOptions(t, "")
	o2.Settings, o2.BlipExe, o2.DataDir = o.Settings, o.BlipExe, o.DataDir
	if err := Install(o2); err != nil || !strings.Contains(out2.String(), "already") {
		t.Errorf("second install: %v\n%s", err, out2)
	}

	// Uninstall gives back the original file and clears status files.
	sessions := filepath.Join(o.DataDir, "sessions")
	os.MkdirAll(sessions, 0o755)
	os.WriteFile(filepath.Join(sessions, "x.json"), []byte("{}"), 0o644)
	o.Now = o.Now.Add(time.Minute)
	o.In = strings.NewReader("y\n")
	if err := Uninstall(o); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(o.Settings)
	if string(after) != original {
		t.Errorf("uninstall didn't restore the file:\n%s", after)
	}
	if _, err := os.Stat(sessions); !os.IsNotExist(err) {
		t.Error("status files left behind")
	}
}

func TestInstallCreatesSettings(t *testing.T) {
	o, _ := testOptions(t, "")
	o.Yes = true
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(o.Settings)
	if err != nil || len(blipCount(t, string(data))) != len(Hooks) {
		t.Errorf("settings not created: %v\n%s", err, data)
	}
}

func TestInstallLeavesBrokenSettingsAlone(t *testing.T) {
	o, _ := testOptions(t, "")
	o.Yes = true
	os.MkdirAll(filepath.Dir(o.Settings), 0o755)
	os.WriteFile(o.Settings, []byte(`{"model": `), 0o644)
	if err := Install(o); err == nil || !strings.Contains(err.Error(), "nothing was changed") {
		t.Errorf("got %v", err)
	}
	if got, _ := os.ReadFile(o.Settings); string(got) != `{"model": ` {
		t.Error("broken file was changed")
	}
}

func TestInstallUpdateWording(t *testing.T) {
	o, out := testOptions(t, "n\n")
	os.MkdirAll(filepath.Dir(o.Settings), 0o755)
	// Installed by an older Blip with one hook fewer.
	old := `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"` + HookCommand(o.BlipExe) + `","args":["hook"]}]}]}}`
	os.WriteFile(o.Settings, []byte(old), 0o644)
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "update its hooks") || !strings.Contains(out.String(), "Update Blip?") {
		t.Errorf("summary:\n%s", out)
	}
}

// editWhileAsked is a y/N answer that saves a change to settings.json while
// the question is open, as if the user edited it in another window.
type editWhileAsked struct {
	settings, contents string
	edited             bool
}

func (e *editWhileAsked) Read(p []byte) (int, error) {
	if !e.edited {
		e.edited = true
		if err := os.WriteFile(e.settings, []byte(e.contents), 0o644); err != nil {
			return 0, err
		}
	}
	return copy(p, "y\n"), nil
}

func TestEditDuringQuestion(t *testing.T) {
	o, out := testOptions(t, "")
	os.MkdirAll(filepath.Dir(o.Settings), 0o755)
	os.WriteFile(o.Settings, []byte(`{"model": "opus"}`), 0o644)
	edited := `{"model": "opus", "theme": "dark"}`
	o.In = &editWhileAsked{settings: o.Settings, contents: edited}
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(o.Settings)
	if !strings.Contains(string(got), `"theme": "dark"`) || len(blipCount(t, string(got))) != len(Hooks) {
		t.Errorf("install lost the edit or the hooks:\n%s", got)
	}
	if !strings.Contains(out.String(), "changed while you were answering") {
		t.Errorf("install didn't say the file changed:\n%s", out)
	}
	if backup, _ := os.ReadFile(BackupPath(o.Settings, o.Now)); string(backup) != edited {
		t.Errorf("install's backup isn't the edited file: %s", backup)
	}

	// Uninstall, with another key added while it asks.
	o.Now = o.Now.Add(time.Minute)
	out.Reset()
	withHooks := strings.Replace(string(got), `"theme": "dark"`, `"theme": "dark", "verbose": true`, 1)
	o.In = &editWhileAsked{settings: o.Settings, contents: withHooks}
	if err := Uninstall(o); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(o.Settings)
	if !strings.Contains(string(got), `"verbose": true`) || len(blipCount(t, string(got))) != 0 {
		t.Errorf("uninstall lost the edit or kept the hooks:\n%s", got)
	}
	if !strings.Contains(out.String(), "changed while you were answering") {
		t.Errorf("uninstall didn't say the file changed:\n%s", out)
	}
}

func TestInstallKeepsBOM(t *testing.T) {
	o, out := testOptions(t, "")
	o.Yes = true
	os.MkdirAll(filepath.Dir(o.Settings), 0o755)
	os.WriteFile(o.Settings, []byte("\xEF\xBB\xBF{\"model\": \"opus\"}"), 0o644)
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	installed, _ := os.ReadFile(o.Settings)
	if !strings.HasPrefix(string(installed), "\xEF\xBB\xBF") {
		t.Errorf("BOM lost:\n%q", installed)
	}
	out.Reset()
	if err := Install(o); err != nil || !strings.Contains(out.String(), "Nothing to do") {
		t.Errorf("second install: %v\n%s", err, out)
	}
	if again, _ := os.ReadFile(o.Settings); string(again) != string(installed) {
		t.Error("second install changed the file")
	}
}

func TestUninstallBrokenSettings(t *testing.T) {
	broken := "{\n  \"hooks\": {\n    \"Stop\": [{\"hooks\": [{\"type\": \"command\",\n" +
		"      \"command\": \"C:/Users/x/AppData/Local/Blip/blip.exe\", \"args\": [\"hook\"]}]}]\n  },\n  \"model\": \n}\n"
	for _, tc := range []struct {
		name, settings string
		wantErr        bool
	}{
		{"Blip's hooks", broken, true},
		{"no Blip hooks", `{"model": `, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o, out := testOptions(t, "")
			o.Yes = true
			sessions := filepath.Join(o.DataDir, "sessions")
			os.MkdirAll(sessions, 0o755)
			os.MkdirAll(filepath.Dir(o.Settings), 0o755)
			os.WriteFile(o.Settings, []byte(tc.settings), 0o644)

			err := Uninstall(o)
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), "Delete line 4 by hand") {
					t.Errorf("want an error naming line 4, got %v", err)
				}
			} else if err != nil {
				t.Errorf("got %v", err)
			}
			if _, err := os.Stat(sessions); !os.IsNotExist(err) {
				t.Error("status files left behind")
			}
			if got, _ := os.ReadFile(o.Settings); string(got) != tc.settings {
				t.Error("broken file was changed")
			}
			if !strings.Contains(out.String(), "isn't valid JSON") {
				t.Errorf("summary doesn't say the file is broken:\n%s", out)
			}
		})
	}
}

func TestBackupNeverOverwrites(t *testing.T) {
	o, _ := testOptions(t, "")
	o.Yes = true
	os.MkdirAll(filepath.Dir(o.Settings), 0o755)
	original := `{"model": "opus"}`
	os.WriteFile(o.Settings, []byte(original), 0o644)
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	installed, _ := os.ReadFile(o.Settings)
	if err := Uninstall(o); err != nil { // the same second: same o.Now
		t.Fatal(err)
	}
	first, _ := os.ReadFile(BackupPath(o.Settings, o.Now))
	second, _ := os.ReadFile(strings.TrimSuffix(BackupPath(o.Settings, o.Now), ".bak") + "-2.bak")
	if string(first) != original || string(second) != string(installed) {
		t.Errorf("backups:\nfirst  %s\nsecond %s", first, second)
	}
}

func TestWriteThroughSymlink(t *testing.T) {
	o, _ := testOptions(t, "")
	o.Yes = true
	target := filepath.Join(t.TempDir(), "dotfiles", "settings.json")
	os.MkdirAll(filepath.Dir(target), 0o755)
	os.WriteFile(target, []byte(`{"model": "opus"}`), 0o644)
	os.MkdirAll(filepath.Dir(o.Settings), 0o755)
	if err := os.Symlink(target, o.Settings); err != nil {
		t.Skipf("can't make a symbolic link here (needs Developer Mode or admin): %v", err)
	}
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(o.Settings); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("settings.json isn't a link any more: %v", err)
	}
	got, _ := os.ReadFile(target)
	if len(blipCount(t, string(got))) != len(Hooks) {
		t.Errorf("the linked file has no hooks:\n%s", got)
	}
}

func TestBlipLines(t *testing.T) {
	data := "{\n" +
		`"a": {"command": "C:/Users/x/Blip/blip.exe", "args": ["hook"]},` + "\n" + // 2
		`"b": {"type": "command", "command": "my-tool blip.exe later"},` + "\n" +
		`"c": {"command":"C:\\Users\\Ann Lee\\Blip\\blip.exe",` + "\n" + // 4
		`"d": "command", "e": 1` + "\n"
	got := blipLines([]byte(data))
	if len(got) != 2 || got[0] != 2 || got[1] != 4 {
		t.Errorf("got %v, want [2 4]", got)
	}
}
