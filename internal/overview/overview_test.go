package overview

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/RyanDBurke/blip/internal/art"
	"github.com/RyanDBurke/blip/internal/session"
)

var t0 = time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)

func TestOverall(t *testing.T) {
	e := func(states ...session.State) []Entry {
		var out []Entry
		for _, s := range states {
			out = append(out, Entry{State: s})
		}
		return out
	}
	tests := []struct {
		entries []Entry
		want    art.State
	}{
		{nil, art.Sleeping},
		{e(session.Ready), art.Sleeping},
		{e(session.Ready, session.Done), art.Done},
		{e(session.Done, session.Working), art.Working},
		{e(session.Working, session.Needs, session.Done), art.Needs},
		{e(session.Working, session.Failed, session.Done), art.Needs}, // the same red
	}
	for _, tt := range tests {
		if got := Overall(tt.entries); got != tt.want {
			t.Errorf("%v: got %v, want %v", tt.entries, got, tt.want)
		}
	}
}

func TestSortAndTip(t *testing.T) {
	entries := []Entry{
		{Title: "old done", State: session.Done, Updated: t0},
		{Title: "api", State: session.Working, Updated: t0},
		{Title: "new done", State: session.Done, Updated: t0.Add(time.Minute)},
		{Title: "blip", State: session.Needs, Updated: t0},
		{Title: "web", State: session.Failed, Updated: t0.Add(time.Minute)},
	}
	Sort(entries)
	want := "web: API error\nblip: Needs your input\napi: Thinking\nnew done: Done\nold done: Done"
	if got := Tip(entries); got != want {
		t.Errorf("tip:\n%s\nwant:\n%s", got, want)
	}
	if got := Tip(nil); got != "No sessions open: Sleeping" {
		t.Errorf("empty tip %q", got)
	}
}

func TestTipFitsWindowsLimit(t *testing.T) {
	var entries []Entry
	for i := 0; i < 10; i++ {
		entries = append(entries, Entry{Title: strings.Repeat("x", 20), State: session.Working})
	}
	tip := Tip(entries)
	if utf16Len(tip) > maxTip || !strings.HasSuffix(tip, " more") {
		t.Errorf("tip too long or missing +N more (%d): %q", utf16Len(tip), tip)
	}
	long := Tip([]Entry{{Title: strings.Repeat("é", 300), State: session.Done}, {Title: "b", State: session.Done}})
	if utf16Len(long) > maxTip || !strings.Contains(long, "…: Done\n+1 more") {
		t.Errorf("long title not cut (%d): %q", utf16Len(long), long)
	}
}

func writeStatus(t *testing.T, dir string, s session.Status) {
	t.Helper()
	if err := session.Write(dir, s); err != nil {
		t.Fatal(err)
	}
}

func TestReaderTitles(t *testing.T) {
	dir := t.TempDir()
	writeStatus(t, dir, session.Status{SessionID: "aaaa1111", State: session.Working, Cwd: `C:\work\api`, Updated: t0})
	writeStatus(t, dir, session.Status{SessionID: "bbbb2222", State: session.Needs,
		TranscriptPath: "../transcript/testdata/renamed.jsonl", Cwd: `C:\work\blip`, Updated: t0})
	r := Reader{Dir: dir}
	entries := r.Entries()
	if icon, tip := Overall(entries), Tip(entries); icon != art.Needs || tip != "[blip]: Needs your input\napi: Thinking" {
		t.Errorf("got %v %q", icon, tip)
	}
}

// Titles and folder names come from outside, so each is made a single line
// that Windows can show.
func TestReaderCleansTitles(t *testing.T) {
	tests := []struct {
		name, line, cwd, want string
	}{
		{"zero in generated title", `{"type":"ai-title","aiTitle":"a\u0000b"}`, `C:\work\api`, "a b"},
		{"zero in renamed title", `{"type":"custom-title","customTitle":"a\u0000b"}`, `C:\work\api`, "a b"},
		{"line breaks and tabs", `{"type":"ai-title","aiTitle":"a\r\nb\tc\u0085d\u2028e\n"}`, `C:\work\api`, "a b c d e"},
		{"blank title", `{"type":"ai-title","aiTitle":" \n\u0000 "}`, `C:\work\api`, "api"},
		{"zero in folder", `{}`, "C:\\work\\a\x00b", "a b"},
		{"blank title, no folder", `{"type":"ai-title","aiTitle":"\n"}`, "", "session aaaa1111"},
		{"blank title and folder", `{"type":"ai-title","aiTitle":"\n"}`, "C:\\work\\\x00", "session aaaa1111"},
		{"ordinary title", `{"type":"ai-title","aiTitle":"Café 🐶 & co"}`, `C:\work\api`, "Café 🐶 & co"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			history := filepath.Join(t.TempDir(), "history.jsonl")
			if err := os.WriteFile(history, []byte(tt.line+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			if err := session.Write(dir, session.Status{SessionID: "aaaa1111", State: session.Done,
				TranscriptPath: history, Cwd: tt.cwd, Updated: t0}); err != nil {
				t.Fatal(err)
			}
			r := Reader{Dir: dir}
			entries := r.Entries()
			if len(entries) != 1 || entries[0].Title != tt.want {
				t.Errorf("got %+v, want one session titled %q", entries, tt.want)
			}
		})
	}
}

// Stopped and done sessions share the green dot, but not the label.
func TestReaderStopped(t *testing.T) {
	dir := t.TempDir()
	for _, s := range []session.Status{
		{SessionID: "aaaa1111", State: session.Stopped, Cwd: `C:\work\api`, Updated: t0.Add(time.Minute)},
		{SessionID: "bbbb2222", State: session.Done, Cwd: `C:\work\web`, Updated: t0},
	} {
		if err := session.Write(dir, s); err != nil {
			t.Fatal(err)
		}
	}
	r := Reader{Dir: dir}
	entries := r.Entries()
	if icon, tip := Overall(entries), Tip(entries); icon != art.Stopped || tip != "api: Stopped\nweb: Done" {
		t.Errorf("got %v %q", icon, tip)
	}
}

// A list makes its Status column wide enough for these, so none may be missing.
func TestStatuses(t *testing.T) {
	all := Statuses()
	for _, s := range []session.State{session.Ready, session.Working, session.Needs, session.Failed, session.Done, session.Stopped, "unknown"} {
		if got := (Entry{State: s}).Status(); !slices.Contains(all, got) {
			t.Errorf("%q (%s) isn't in %q", got, s, all)
		}
	}
	if !slices.Contains(all, Sleeping) || !slices.Contains(all, Closed) {
		t.Errorf("no %s or %s in %q", Sleeping, Closed, all)
	}
}
