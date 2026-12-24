package setup

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// unzipped puts fake programs in a "downloaded" folder, as if a release zip
// had been unzipped there, and points o.BlipExe at it.
func unzipped(t *testing.T, o *Options, contents string) string {
	t.Helper()
	dir := filepath.Join(filepath.Dir(o.DataDir), "Downloads", "Blip-0.2.0-x64")
	// Issue #58: setup errors are ignored in this file
	os.MkdirAll(dir, 0o755)
	for _, name := range Programs {
		os.WriteFile(filepath.Join(dir, name), []byte(name+" "+contents), 0o755)
	}
	o.BlipExe = filepath.Join(dir, "blip.exe")
	return dir
}

func TestInstallFrom(t *testing.T) {
	dst := `C:\Users\me\AppData\Local\Blip`
	tests := []struct {
		src  string
		copy bool
	}{
		{`C:\Users\me\AppData\Local\Blip`, false},  // already installed (build.ps1)
		{`c:\users\ME\appdata\local\blip\`, false}, // same folder, other spelling
		{`C:\Users\me\Downloads\Blip-0.2.0-x64`, true},
		{`C:\Users\me\AppData\Local\Microsoft\WinGet\Packages\RyanDBurke.Blip_Microsoft.Winget.Source_8wekyb3d8bbwe`, false},
		{`C:\Program Files\WinGet\Packages\RyanDBurke.Blip_Microsoft.Winget.Source_8wekyb3d8bbwe`, false},
		{`C:\Users\me\WinGetStuff\Blip`, true}, // only a real packages folder counts
	}
	for _, tt := range tests {
		if got := installFrom(tt.src, dst); got != tt.copy {
			t.Errorf("installFrom(%q) = %v, want %v", tt.src, got, tt.copy)
		}
	}
}

func TestInstallCopiesFromDownload(t *testing.T) {
	o, out := testOptions(t, "y\n")
	src := unzipped(t, &o, "v1")

	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	for _, name := range Programs {
		got, err := os.ReadFile(filepath.Join(o.DataDir, name))
		if err != nil || string(got) != name+" v1" {
			t.Errorf("%s not copied: %q, %v", name, got, err)
		}
	}
	settings, _ := os.ReadFile(o.Settings)
	installed := HookCommand(filepath.Join(o.DataDir, "blip.exe"))
	if !strings.Contains(string(settings), jsonString(installed)) {
		t.Errorf("hooks don't run the installed copy %s:\n%s", installed, settings)
	}
	if strings.Contains(string(settings), "Downloads") {
		t.Errorf("hooks still point at the download:\n%s", settings)
	}
	for _, want := range []string{"copy its programs", "You can delete " + src} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output doesn't say %q:\n%s", want, out)
		}
	}

	// The same download again: nothing to do, no question asked.
	o.In, out = strings.NewReader(""), &strings.Builder{}
	o.Out = out
	if err := Install(o); err != nil || !strings.Contains(out.String(), "already installed") {
		t.Errorf("second install: %v\n%s", err, out)
	}

	// A newer download: the programs are updated even though the hooks are
	// the same.
	unzipped(t, &o, "v2")
	o.In, out = strings.NewReader("y\n"), &strings.Builder{}
	o.Out = out
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(o.DataDir, "blip-tray.exe")); string(got) != "blip-tray.exe v2" {
		t.Errorf("not updated: %q", got)
	}
	if !strings.Contains(out.String(), "update its programs") || !strings.Contains(out.String(), "Update Blip?") {
		t.Errorf("update output:\n%s", out)
	}
	if strings.Contains(out.String(), "Settings file") {
		t.Errorf("unchanged hooks were described as a change:\n%s", out)
	}
}

func TestInstallNoCopyAnswerNo(t *testing.T) {
	o, _ := testOptions(t, "n\n")
	unzipped(t, &o, "v1")
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(o.DataDir, "blip.exe")); err == nil {
		t.Error("answering no still copied the programs")
	}
}

func TestInstallMissingTray(t *testing.T) {
	o, _ := testOptions(t, "y\n")
	src := unzipped(t, &o, "v1")
	os.Remove(filepath.Join(src, "blip-tray.exe"))
	err := Install(o)
	if err == nil || !strings.Contains(err.Error(), "blip-tray.exe isn't next to blip.exe") {
		t.Errorf("err = %v", err)
	}
	if _, statErr := os.Stat(o.Settings); statErr == nil {
		t.Error("settings were written anyway")
	}
}

func TestReplaceFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blip.exe")
	os.WriteFile(path, []byte("old"), 0o755)
	os.WriteFile(path+".old", []byte("leftover"), 0o755) // from an earlier install

	if err := replaceFile(path, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "new" {
		t.Errorf("content = %q", got)
	}
	for _, extra := range []string{".new", ".old"} {
		if _, err := os.Stat(path + extra); err == nil {
			t.Errorf("%s left behind", extra)
		}
	}
}

// jsonString is s as it appears inside a JSON string (backslashes doubled).
func jsonString(s string) string {
	return strings.ReplaceAll(s, `\`, `\\`)
}

// TestDetachedLeavesFolderFree starts a real program while in a folder, as
// the tray is started from an unzipped download, and checks that the folder
// can be deleted while the program runs. Windows won't delete a folder that
// is a running program's working directory.
func TestDetachedLeavesFolderFree(t *testing.T) {
	if os.Getenv("BLIP_TEST_CHILD") != "" {
		// This is the started program: say it's running, then wait for the
		// test to close our input.
		os.Stdout.WriteString("running\n")
		io.Copy(io.Discard, os.Stdin)
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "Blip-0.2.0-x64")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	cmd := detachedCommand(exe, "-test.run=^TestDetachedLeavesFolderFree$")
	cmd.Env = append(os.Environ(), "BLIP_TEST_CHILD=1")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	// In a subtest so that t.Chdir leaves dir again once the program has
	// started: otherwise this test would lock dir itself.
	started := t.Run("start", func(t *testing.T) {
		t.Chdir(dir)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
	})
	if !started {
		return
	}
	t.Cleanup(func() {
		stdin.Close()
		cmd.Wait()
	})
	if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || line != "running\n" {
		t.Fatalf("program didn't start: %q, %v", line, err)
	}

	if err := os.Remove(dir); err != nil {
		t.Errorf("folder is locked while the program runs: %v", err)
	}
}

func TestWaitForTray(t *testing.T) {
	errStart := errors.New("can't start")
	tests := []struct {
		name     string
		start    error
		appears  int // how many checks until it's there; 0 is never
		want     string
		noChecks bool
	}{
		{name: "there at once", appears: 1},
		{name: "appears late", appears: 3},
		{name: "can't start", start: errStart, want: "can't start", noChecks: true},
		{name: "never appears", want: "hasn't appeared"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checks := 0
			running := func() bool { checks++; return tt.appears != 0 && checks >= tt.appears }
			wait := 5 * time.Second
			if tt.appears == 0 {
				wait = 100 * time.Millisecond
			}
			err := waitForTray(func() error { return tt.start }, running, wait)
			if got := fmt.Sprint(err); (err != nil) != (tt.want != "") || !strings.Contains(got, tt.want) && err != nil {
				t.Errorf("error %v, want %q", err, tt.want)
			}
			if tt.noChecks && checks != 0 {
				t.Errorf("waited for a tray that couldn't start")
			}
		})
	}
}
