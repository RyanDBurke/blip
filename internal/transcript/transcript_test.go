package transcript

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTitle(t *testing.T) {
	tests := []struct{ file, want string }{
		{"ai-only.jsonl", "Better title"}, // the latest generated title
		{"renamed.jsonl", "[blip]"},       // a /rename wins over generated titles
		{"untitled.jsonl", ""},
		{"missing.jsonl", ""},
	}
	var titles Titles
	for _, tt := range tests {
		if got := titles.Title(filepath.Join("testdata", tt.file)); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.file, got, tt.want)
		}
	}
}

// A title near the start of a big file is found, and so is one added later.
func TestTitleBigFileAndCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "big.jsonl")
	filler := strings.Repeat(`{"type":"assistant","message":{"content":"`+strings.Repeat("x", 200)+`"}}`+"\n", 4000)
	// Issue #58: setup errors are ignored in this file
	os.WriteFile(path, []byte(`{"type":"ai-title","aiTitle":"Early"}`+"\n"+filler), 0o644)
	var titles Titles
	if got := titles.Title(path); got != "Early" {
		t.Fatalf("got %q, want Early", got)
	}
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"type":"ai-title","aiTitle":"Later"}` + "\n")
	f.Close()
	if got := titles.Title(path); got != "Later" {
		t.Errorf("after growth got %q, want Later", got)
	}
}

// Lines of a history file, as the tests below build them.
const (
	message   = `{"type":"assistant","message":{"content":"ok"}}` + "\n"
	generated = `{"type":"ai-title","aiTitle":"Generated"}` + "\n"
)

func renamed(name string) string {
	return `{"type":"custom-title","customTitle":"` + name + `"}` + "\n"
}

// manyMessages is over 512 KB of conversation without a title.
func manyMessages() string {
	return strings.Repeat(message, 600<<10/len(message))
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func add(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteString(text)
	if err := errors.Join(err, f.Close()); err != nil {
		t.Fatal(err)
	}
}

// Each step changes the history file, then the title is read again.
func TestTitleAsFileChanges(t *testing.T) {
	type step struct {
		change func(t *testing.T, path, text string)
		text   string
		want   string
	}
	tests := []struct {
		name  string
		steps []step
	}{
		{"rename long before a generated title, first read", []step{
			{write, renamed("Mine") + manyMessages() + generated, "Mine"},
		}},
		{"rename long before a generated title, file grows", []step{
			{write, renamed("Mine"), "Mine"},
			{add, manyMessages(), "Mine"},
			{add, generated, "Mine"},
		}},
		{"renamed again", []step{
			{write, renamed("Mine") + manyMessages(), "Mine"},
			{add, renamed("Newer") + generated, "Newer"},
		}},
		{"read once: a changed old part isn't noticed", []step{
			{write, renamed("Mine") + manyMessages(), "Mine"},
			{write, renamed("Else") + manyMessages() + message, "Mine"},
		}},
		{"line written in two halves", []step{
			{write, renamed("Mine"), "Mine"},
			{add, renamed("Newer")[:30], "Mine"},
			{add, renamed("Newer")[30:], "Newer"},
		}},
		{"replaced by a shorter file", []step{
			{write, renamed("Mine") + message + message, "Mine"},
			{write, generated, "Generated"},
		}},
		{"after a very long line", []step{
			{write, `{"type":"user","message":"` + strings.Repeat("x", 200<<10) + `"}` + "\n" + renamed("Mine"), "Mine"},
		}},
		{"file goes missing", []step{
			{write, renamed("Mine"), "Mine"},
			{func(t *testing.T, path, _ string) {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}, "", "Mine"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "history.jsonl")
			var titles Titles
			for i, s := range tt.steps {
				s.change(t, path, s.text)
				if got := titles.Title(path); got != s.want {
					t.Errorf("step %d: got %q, want %q", i+1, got, s.want)
				}
			}
		})
	}
}
