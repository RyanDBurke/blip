package transcript

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Lines shaped like Claude Code's history files (made-up content).
const (
	userPrompt   = `{"type":"user","timestamp":"2026-12-16T10:00:00.000Z","message":{"role":"user","content":"add a test"}}`
	assistantUse = `{"type":"assistant","timestamp":"2026-12-16T10:00:05.000Z","message":{"role":"assistant","content":[{"type":"tool_use","name":"Bash"}]}}`
	toolResult   = `{"type":"user","timestamp":"2026-12-16T10:00:06.000Z","message":{"role":"user","content":[{"type":"tool_result","content":"ok"}]}}`
	interrupt    = `{"type":"user","timestamp":"2026-12-16T10:00:10.000Z","message":{"role":"user","content":[{"type":"text","text":"[Request interrupted by user]"}]}}`
	toolDenied   = `{"type":"user","timestamp":"2026-12-16T10:00:10.000Z","message":{"role":"user","content":[{"type":"text","text":"[Request interrupted by user for tool use]"}]}}`
	typedLikeIt  = `{"type":"user","timestamp":"2026-12-16T10:00:10.000Z","message":{"role":"user","content":"[Request interrupted by user] is what it says"}}`
	snapshot     = `{"type":"file-history-snapshot","messageId":"x"}`
	aiTitle      = `{"type":"ai-title","aiTitle":"Add a test"}`
	laterPrompt  = `{"type":"user","timestamp":"2026-12-16T10:01:00.000Z","message":{"role":"user","content":"try again"}}`
)

func writeLines(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestInterruptedSince(t *testing.T) {
	before := time.Date(2026, 12, 16, 10, 0, 7, 0, time.UTC) // last hook event before the Esc
	after := time.Date(2026, 12, 16, 10, 0, 30, 0, time.UTC) // a hook event after it

	tests := []struct {
		name  string
		lines []string
		since time.Time
		want  bool
	}{
		{"still working", []string{userPrompt, assistantUse, toolResult}, before, false},
		{"esc", []string{userPrompt, assistantUse, interrupt}, before, true},
		{"permission turned down", []string{userPrompt, assistantUse, toolDenied}, before, true},
		{"esc then bookkeeping lines", []string{userPrompt, interrupt, snapshot, aiTitle}, before, true},
		{"esc older than the last hook event", []string{userPrompt, interrupt}, after, false},
		{"esc then a new prompt", []string{userPrompt, interrupt, laterPrompt}, before, false},
		{"user typed the words", []string{typedLikeIt}, before, false},
		{"half-written last line", []string{userPrompt, interrupt, `{"type":"assis`}, before, true},
		{"empty file", nil, before, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var in Interrupts
			if got := in.Since(writeLines(t, tt.lines...), tt.since); got != tt.want {
				t.Errorf("Since = %v, want %v", got, tt.want)
			}
		})
	}

	var in Interrupts
	if in.Since("", before) || in.Since(filepath.Join(t.TempDir(), "missing.jsonl"), before) {
		t.Error("a missing file counts as interrupted")
	}
}

// The interrupt is found at the end of a big file, and the cache notices
// when the file grows.
func TestInterruptedBigFileAndCache(t *testing.T) {
	big := strings.Repeat(assistantUse+"\n", 10000) // ~1.3 MB
	path := writeLines(t, big+userPrompt, interrupt)
	since := time.Date(2026, 12, 16, 10, 0, 7, 0, time.UTC)

	var in Interrupts
	if !in.Since(path, since) {
		t.Fatal("interrupt at the end of a big file not found")
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	// AUDIT_0035: setup errors are ignored in this file (see docs/audit.md)
	f.WriteString(laterPrompt + "\n")
	f.Close()
	if in.Since(path, since) {
		t.Error("still interrupted after a new prompt was added")
	}
}
