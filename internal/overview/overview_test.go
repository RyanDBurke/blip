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
	if got := Tip(nil); got != "Blip is sleeping" {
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
	session.Write(dir, session.Status{SessionID: "aaaa1111", State: session.Working, Cwd: `C:\work\api`, Updated: t0})
	session.Write(dir, session.Status{SessionID: "bbbb2222", State: session.Needs,
		TranscriptPath: "../transcript/testdata/renamed.jsonl", Cwd: `C:\work\blip`, Updated: t0})
	r := Reader{Dir: dir}
	icon, tip := r.Current()
	if icon != art.Needs || tip != "[blip]: NEEDS YOUR INPUT\napi: THINKING..." {
		t.Errorf("got %v %q", icon, tip)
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
	if icon != art.Stopped || tip != "api: stopped\nweb: DONE" {
		t.Errorf("got %v %q", icon, tip)
	}

	// A later hook event (a new prompt) wins over the old interrupt.
	session.Write(dir, session.Status{SessionID: "aaaa1111", State: session.Working,
		TranscriptPath: history, Cwd: `C:\work\api`, Updated: t0.Add(time.Minute)})
	if icon, _ := r.Current(); icon != art.Working {
		t.Errorf("after a new prompt got %v, want working", icon)
	}
}

func TestClearFinished(t *testing.T) {
	dir := t.TempDir()
	history := filepath.Join(dir, "history.jsonl")
	os.WriteFile(history, []byte(
		`{"type":"user","timestamp":"2026-12-16T09:00:05Z","message":{"content":[{"type":"text","text":"[Request interrupted by user]"}]}}`+"\n"), 0o644)
	for id, st := range map[string]session.State{
		"done1": session.Done, "work1": session.Working, "need1": session.Needs, "ready1": session.Ready,
	} {
		session.Write(dir, session.Status{SessionID: id, State: st, Cwd: `C:\w\` + id, Updated: t0})
	}
	// Working per the hook, but stopped with Esc: counts as finished.
	session.Write(dir, session.Status{SessionID: "stop1", State: session.Working, TranscriptPath: history, Updated: t0})

	r := Reader{Dir: dir}
	r.ClearFinished()
	var left []string
	for _, e := range r.Entries() {
		left = append(left, e.ID)
	}
	if strings.Join(left, " ") != "need1 work1 ready1" {
		t.Errorf("left %v, want [need1 work1 ready1]", left)
	}
}
