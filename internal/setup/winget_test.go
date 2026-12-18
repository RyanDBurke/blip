package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// wingetLayout makes a fake winget package folder and a Blip home folder,
// each with a blip-tray.exe holding the given contents ("" for none).
func wingetLayout(t *testing.T, wingetContents, homeContents string) (wingetTray, home string) {
	t.Helper()
	root := t.TempDir()
	pkg := filepath.Join(root, "Microsoft", "WinGet", "Packages", "RyanDBurke.Blip_Microsoft.Winget.Source_8wekyb3d8bbwe")
	home = filepath.Join(root, "Blip")
	for dir, contents := range map[string]string{pkg: wingetContents, home: homeContents} {
		// AUDIT_0035: setup errors are ignored in this file (see docs/audit.md)
		os.MkdirAll(dir, 0o755)
		if contents != "" {
			os.WriteFile(filepath.Join(dir, "blip-tray.exe"), []byte(contents), 0o755)
		}
	}
	return filepath.Join(pkg, "blip-tray.exe"), home
}

func TestPlanTrayStart(t *testing.T) {
	tests := []struct {
		name           string
		winget, inHome string // blip-tray.exe contents in each folder
		exeInWinget    bool   // the starting tray is winget's (else the home copy)
		recorded       bool   // MoveTrayHome has recorded winget's tray
		want           TrayStart
	}{
		{"zip install", "", "v1", false, false, RunHere},
		{"started from winget's folder", "v1", "", true, false, MoveHome},
		{"winget's, home copy already current", "v1", "v1", true, true, MoveHome},
		{"home copy of winget's, current", "v1", "v1", false, true, RunHere},
		{"home copy, winget upgraded meanwhile", "v2", "v1", false, true, Refresh},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wingetTray, home := wingetLayout(t, tt.winget, tt.inHome)
			exe := HomeTray(home)
			if tt.exeInWinget {
				exe = wingetTray
			}
			recorded := ""
			if tt.recorded {
				recorded = wingetTray
			}
			if got := PlanTrayStart(exe, home, recorded); got != tt.want {
				t.Errorf("PlanTrayStart = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPlanTrayStartElsewhere(t *testing.T) {
	// A tray outside both folders (e.g. dist\x64 while developing) runs
	// where it is, even if a winget tray is recorded.
	wingetTray, home := wingetLayout(t, "v2", "v1")
	other := filepath.Join(t.TempDir(), "blip-tray.exe")
	os.WriteFile(other, []byte("v1"), 0o755)
	if got := PlanTrayStart(other, home, wingetTray); got != RunHere {
		t.Errorf("PlanTrayStart = %v, want RunHere", got)
	}
}

func TestCopyTrayHome(t *testing.T) {
	wingetTray, home := wingetLayout(t, "v1", "")

	copied, err := copyTrayHome(wingetTray, home)
	if err != nil || !copied {
		t.Fatalf("first copy: copied=%v err=%v", copied, err)
	}
	if got, _ := os.ReadFile(HomeTray(home)); string(got) != "v1" {
		t.Errorf("home copy = %q", got)
	}

	// The same again: nothing to copy.
	if copied, err := copyTrayHome(wingetTray, home); err != nil || copied {
		t.Errorf("second copy: copied=%v err=%v, want no copy", copied, err)
	}

	// After an upgrade: copied again.
	os.WriteFile(wingetTray, []byte("v2"), 0o755)
	if copied, err := copyTrayHome(wingetTray, home); err != nil || !copied {
		t.Errorf("after upgrade: copied=%v err=%v", copied, err)
	}
	if got, _ := os.ReadFile(HomeTray(home)); string(got) != "v2" {
		t.Errorf("home copy after upgrade = %q", got)
	}
}

func TestWatchTray(t *testing.T) {
	tests := []struct {
		name     string
		change   func(path string)
		wantGone bool
	}{
		{"upgraded", func(p string) { os.WriteFile(p, []byte("a newer, longer version"), 0o755) }, false},
		{"uninstalled", func(p string) { os.Remove(p) }, true},
		{"upgraded by delete, then write", func(p string) {
			os.Remove(p)
			// AUDIT_0034: depends on timing; a slow machine can fail it (see docs/audit.md)
			time.Sleep(15 * time.Millisecond) // missing for about one check
			os.WriteFile(p, []byte("a newer, longer version"), 0o755)
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wingetTray, _ := wingetLayout(t, "v1", "")
			result := make(chan bool, 1)
			go WatchTray(wingetTray, 10*time.Millisecond, func(gone bool) { result <- gone })

			// AUDIT_0034: depends on timing; a slow machine can fail it (see docs/audit.md)
			time.Sleep(30 * time.Millisecond) // nothing has changed yet
			select {
			case gone := <-result:
				t.Fatalf("reported a change (gone=%v) before anything changed", gone)
			default:
			}

			tt.change(wingetTray)
			select {
			case gone := <-result:
				if gone != tt.wantGone {
					t.Errorf("gone = %v, want %v", gone, tt.wantGone)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("change not noticed")
			}
		})
	}
}

func TestWatchTrayMissingAtStart(t *testing.T) {
	// Blip starts while winget is mid-upgrade: the file reappearing is an
	// upgrade, not an uninstall.
	wingetTray, _ := wingetLayout(t, "", "")
	result := make(chan bool, 1)
	go WatchTray(wingetTray, 10*time.Millisecond, func(gone bool) { result <- gone })
	// AUDIT_0034: depends on timing; a slow machine can fail it (see docs/audit.md)
	time.Sleep(30 * time.Millisecond)
	os.WriteFile(wingetTray, []byte("v2"), 0o755)
	select {
	case gone := <-result:
		if gone {
			t.Error("reported gone, want upgraded")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("change not noticed")
	}
}

func TestAfterWingetUninstall(t *testing.T) {
	now := time.Date(2026, 12, 17, 18, 0, 0, 0, time.UTC)
	const userHook = `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"my-own-script.cmd"}]}]}}`
	tests := []struct {
		name        string
		blipExeGone bool   // winget's blip.exe was deleted
		hooksRun    string // which blip.exe the hooks run: "winget", "other" or "" (no Blip hooks)
		wantCleaned bool
		wantHooks   bool // Blip's hooks are still in settings.json afterward
	}{
		{"uninstalled, hooks run winget's", true, "winget", true, false},
		{"uninstalled, no Blip hooks", true, "", true, false},
		{"uninstalled, hooks run another Blip", true, "other", false, true},
		{"still installed", false, "winget", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wingetTray, _ := wingetLayout(t, "v1", "")
			wingetBlip := filepath.Join(filepath.Dir(wingetTray), "blip.exe")
			if !tt.blipExeGone {
				os.WriteFile(wingetBlip, []byte("blip"), 0o755)
			}
			settingsPath := filepath.Join(t.TempDir(), "settings.json")
			settings := []byte(userHook)
			switch tt.hooksRun {
			case "winget":
				settings, _ = AddHooks(settings, HookCommand(wingetBlip))
			case "other":
				settings, _ = AddHooks(settings, HookCommand(`C:\Program Files\Blip\blip.exe`))
			}
			os.WriteFile(settingsPath, settings, 0o600)

			cleaned, err := afterWingetUninstall(wingetTray, settingsPath, now, false)
			if err != nil {
				t.Fatal(err)
			}
			if cleaned != tt.wantCleaned {
				t.Errorf("cleaned = %v, want %v", cleaned, tt.wantCleaned)
			}
			after, _ := os.ReadFile(settingsPath)
			if got := hasBlipHooks(after); got != tt.wantHooks {
				t.Errorf("Blip hooks left = %v, want %v:\n%s", got, tt.wantHooks, after)
			}
			if !strings.Contains(string(after), "my-own-script.cmd") {
				t.Errorf("the user's own hook was removed:\n%s", after)
			}
			backup := BackupPath(settingsPath, now)
			_, statErr := os.Stat(backup)
			if wantBackup := tt.wantCleaned && tt.hooksRun != ""; (statErr == nil) != wantBackup {
				t.Errorf("backup made = %v, want %v", statErr == nil, wantBackup)
			}
		})
	}
}

func TestPlanCheck(t *testing.T) {
	tests := []struct {
		name      string
		recorded  bool // a winget install is recorded
		blipThere bool // winget's blip.exe still exists
		want      Check
	}{
		{"winget's Blip installed", true, true, CheckNothing},
		{"winget uninstalled Blip", true, false, CheckCleanUp},
		{"nothing recorded", false, false, CheckForget},
		{"nothing recorded, files left", false, true, CheckForget},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wingetTray, _ := wingetLayout(t, "v1", "v1")
			if tt.blipThere {
				os.WriteFile(wingetBlip(wingetTray), []byte("blip"), 0o755)
			}
			recorded := ""
			if tt.recorded {
				recorded = wingetTray
			}
			if got := PlanCheck(recorded); got != tt.want {
				t.Errorf("PlanCheck = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCheckCommand(t *testing.T) {
	// Runs the home copy, never winget's tray: that's the file that's gone.
	got := checkCommand(`C:\Users\R D\AppData\Local\Blip`)
	want := `"C:\Users\R D\AppData\Local\Blip\blip-tray.exe" --winget-check`
	if got != want {
		t.Errorf("checkCommand = %s, want %s", got, want)
	}
}

func TestRunsCommand(t *testing.T) {
	for _, exe := range []string{`C:\Users\a\blip.exe`, `C:\Users\R&D Team\blip.exe`} {
		settings, _ := AddHooks(nil, HookCommand(exe))
		if !runsCommand(settings, HookCommand(exe)) {
			t.Errorf("%s: not found in\n%s", exe, settings)
		}
		if runsCommand(settings, HookCommand(`C:\elsewhere\blip.exe`)) {
			t.Errorf("%s: matched another blip.exe", exe)
		}
	}
}
