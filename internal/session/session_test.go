package session

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestValidID(t *testing.T) {
	tests := []struct {
		id   string
		want bool
	}{
		{"0f91fc99-9661-47ac-ab7d-4a02b716a303", true},
		{"abc_DEF-123", true},
		{"", false},
		{"../evil", false},
		{`a\b`, false},
		{"has space", false},
		{"a.json", false},
	}
	for _, tt := range tests {
		if got := ValidID(tt.id); got != tt.want {
			t.Errorf("ValidID(%q) = %v, want %v", tt.id, got, tt.want)
		}
	}
}

// Open prompts survive a round trip. Files from older versions still load: some
// have no prompts, and some have a "detail", which is no longer saved.
func TestWaiting(t *testing.T) {
	dir := t.TempDir()
	at := time.Date(2026, 12, 16, 18, 40, 5, 123, time.UTC)
	s := Status{SessionID: "new", State: Needs, Updated: at,
		Waiting: []Prompt{{Agent: "a1", Tool: "Bash", Input: "00ff", At: at}, {At: at}},
		Closed:  map[string]time.Time{"": at}}
	if err := Write(dir, s); err != nil {
		t.Fatal(err)
	}
	got, err := Read(dir, "new")
	if err != nil || !reflect.DeepEqual(got, s) {
		t.Errorf("read back %+v (%v), want %+v", got, err, s)
	}

	old := `{"sessionId":"old","state":"needs","event":"PermissionRequest","detail":"permission: Bash","cwd":"","transcriptPath":"","updated":"2026-12-16T18:40:05Z"}`
	if err := os.WriteFile(Path(dir, "old"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := Read(dir, "old"); err != nil || got.State != Needs || len(got.Waiting) != 0 {
		t.Errorf("old file: %+v (%v)", got, err)
	}
}

func TestWriteReadRemove(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 16, 18, 40, 5, 0, time.UTC)
	s := Status{
		SessionID: "0f91fc99-9661-47ac-ab7d-4a02b716a303",
		State:     Working,
		Event:     "UserPromptSubmit",
		Cwd:       `C:\work`,
		ClaudePID: 1234,
		Updated:   now,
	}
	if err := Write(dir, s); err != nil {
		t.Fatal(err)
	}
	// Overwriting works too (rename over an existing file).
	s.State = Done
	if err := Write(dir, s); err != nil {
		t.Fatal(err)
	}
	got, err := Read(dir, s.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != Done || got.ClaudePID != 1234 || !got.Updated.Equal(now) || got.Cwd != `C:\work` {
		t.Errorf("read back %+v", got)
	}

	// No temp files left behind.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != s.SessionID+".json" {
		t.Errorf("folder holds %v, want just the status file", entries)
	}

	if err := Remove(dir, s.SessionID); err != nil {
		t.Fatal(err)
	}
	if err := Remove(dir, s.SessionID); err != nil {
		t.Errorf("removing a missing file should be fine, got %v", err)
	}
}

func TestWriteRejectsBadID(t *testing.T) {
	dir := t.TempDir()
	if err := Write(dir, Status{SessionID: "../x"}); err == nil {
		t.Error("expected an error for a bad session id")
	}
	if _, err := os.Stat(filepath.Join(dir, "..", "x.json")); err == nil {
		t.Error("wrote outside the folder")
	}
}

// Broken or half-written status files are skipped, never fatal.
func TestReadAllSkipsBadFiles(t *testing.T) {
	dir := t.TempDir()
	if err := Write(dir, Status{SessionID: "good", State: Done}); err != nil {
		t.Fatal(err)
	}
	bad := map[string]string{
		"empty.json":       "",
		"half.json":        `{"sessionId":"half","state":"wor`,
		"garbage.json":     "\x00\xff not json",
		"wrong-shape.json": `["a","b"]`,
		"no-id.json":       `{"state":"working"}`,
		"bad-id.json":      `{"sessionId":"..\\evil","state":"working"}`,
		"good.json.1.tmp":  `{"sessionId":"good","state":"working"}`,
		"good.abc123.tmp":  `{"sessionId":"good","state":"working"}`, // from older versions
		"notes.txt":        "hello",
	}
	for name, content := range bad {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "folder.json"), 0o755); err != nil {
		t.Fatal(err)
	}

	all := ReadAll(dir)
	if len(all) != 1 || all[0].SessionID != "good" || all[0].State != Done {
		t.Errorf("ReadAll = %+v, want only the good file", all)
	}
	if ReadAll(filepath.Join(dir, "missing")) != nil {
		t.Error("a missing folder should read as no sessions")
	}
}

// Without LOCALAPPDATA, status files must not land in the current folder.
// (This only looks at the path, which is then the real folder.)
func TestDirIsNeverRelative(t *testing.T) {
	for _, env := range []string{"", "relative"} {
		t.Setenv("LOCALAPPDATA", env)
		got, err := Dir()
		if err != nil || !filepath.IsAbs(got) {
			t.Errorf("LOCALAPPDATA=%q: Dir() = %q, %v, want a full path", env, got, err)
		}
	}
}

// The app's ID goes into a link, so it can't add anything to it.
func TestValidAppSession(t *testing.T) {
	const uuid = "5b9b88e1-c5c7-4e3a-b80b-b7c48e869f6c"
	if !ValidAppSession("local_" + uuid) {
		t.Error("the app's own ID: want valid")
	}
	for _, id := range []string{"", "local_", uuid, "cse_" + uuid, "local_a_b", "local_a&x=1", "local_a/b", "local_a b", "local_" + strings.Repeat("a", 200)} {
		if ValidAppSession(id) {
			t.Errorf("%q: want invalid", id)
		}
	}
}

// A distro's name goes into a path, so it can't be one itself.
func TestValidDistro(t *testing.T) {
	for _, name := range []string{"Ubuntu", "Ubuntu-24.04", "my distro", "Debian_2"} {
		if !ValidDistro(name) {
			t.Errorf("%q: want valid", name)
		}
	}
	for _, name := range []string{"", ".", "..", `a\b`, "a/b", "C:", "a\nb", "a\x00b", strings.Repeat("a", 256)} {
		if ValidDistro(name) {
			t.Errorf("%q: want invalid", name)
		}
	}
}
