package transcript

import (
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

// A title near the start of a big file is found even though only the tail is
// read first; a grown file is re-read.
func TestTitleBigFileAndCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "big.jsonl")
	filler := strings.Repeat(`{"type":"assistant","message":{"content":"`+strings.Repeat("x", 200)+`"}}`+"\n", 4000)
	// AUDIT_0035: setup errors are ignored in this file (see docs/audit.md)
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
