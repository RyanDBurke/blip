package overview

import (
	"os"
	"path/filepath"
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
	}
	Sort(entries)
	want := "blip: NEEDS YOUR INPUT\napi: THINKING...\nnew done: DONE\nold done: DONE"
	if got := Tip(entries); got != want {
		t.Errorf("tip:\n%s\nwant:\n%s", got, want)
	}
	if got := Tip(nil); got != "No sessions open: SLEEPING" {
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
	if utf16Len(long) > maxTip || !strings.Contains(long, "…: DONE\n+1 more") {
		t.Errorf("long title not cut (%d): %q", utf16Len(long), long)
	}
}

func TestReaderTitles(t *testing.T) {
	dir := t.TempDir()
	// Issue #58: setup errors are ignored in this file
	session.Write(dir, session.Status{SessionID: "aaaa1111", State: session.Working, Cwd: `C:\work\api`, Updated: t0})
	session.Write(dir, session.Status{SessionID: "bbbb2222", State: session.Needs,
		TranscriptPath: "../transcript/testdata/renamed.jsonl", Cwd: `C:\work\blip`, Updated: t0})
	r := Reader{Dir: dir}
	icon, tip := r.Current()
	if icon != art.Needs || tip != "[blip]: NEEDS YOUR INPUT\napi: THINKING..." {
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

// A working session whose history file ends in an interrupt shows as stopped.
func TestReaderStopped(t *testing.T) {
	dir := t.TempDir()
	history := filepath.Join(dir, "history.jsonl")
	os.WriteFile(history, []byte(
		`{"type":"user","timestamp":"2026-12-16T09:00:05Z","message":{"content":[{"type":"text","text":"[Request interrupted by user]"}]}}`+"\n"), 0o644)
	session.Write(dir, session.Status{SessionID: "aaaa1111", State: session.Working,
		TranscriptPath: history, Cwd: `C:\work\api`, Updated: t0})
	session.Write(dir, session.Status{SessionID: "bbbb2222", State: session.Done, Cwd: `C:\work\web`, Updated: t0})

	r := Reader{Dir: dir}
	icon, tip := r.Current()
	if icon != art.Stopped || tip != "api: STOPPED\nweb: DONE" {
		t.Errorf("got %v %q", icon, tip)
	}

	// A later hook event (a new prompt) wins over the old interrupt.
	session.Write(dir, session.Status{SessionID: "aaaa1111", State: session.Working,
		TranscriptPath: history, Cwd: `C:\work\api`, Updated: t0.Add(time.Minute)})
	if icon, _ := r.Current(); icon != art.Working {
		t.Errorf("after a new prompt got %v, want working", icon)
	}
}
