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
	// AUDIT_0035: setup errors are ignored in this file (see docs/audit.md)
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
	old := `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"` + HookCommand(o.BlipExe) + `"}]}]}}`
	os.WriteFile(o.Settings, []byte(old), 0o644)
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "update its hooks") || !strings.Contains(out.String(), "Update Blip?") {
		t.Errorf("summary:\n%s", out)
	}
}
