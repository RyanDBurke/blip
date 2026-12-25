package overview

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/RyanDBurke/blip/internal/session"
)

const claudeSession = "0f91fc99-9661-47ac-ab7d-4a02b716a303"

// claudeFile is Claude Code's own file for a session, as it writes them.
func claudeFile(id, status string, prompted, changed time.Time) string {
	ms := func(t time.Time) string { return strconv.FormatInt(t.UnixMilli(), 10) }
	return `{"pid":4242,"sessionId":"` + id + `","status":"` + status + `","statusUpdatedAt":` + ms(changed) + `,"promptedAt":` + ms(prompted) + `}`
}

// A prompt canceled while another program's hook held it up sends no event,
// but Claude Code's own file for the session says it's idle again.
func TestCanceledPrompt(t *testing.T) {
	prompted := t0.Add(-30 * time.Millisecond) // just before the prompt's hook started, at t0
	after := t0.Add(400 * time.Millisecond)
	idle := claudeFile(claudeSession, "idle", prompted, after)
	tests := []struct {
		name, file string // file "" = none
		state      session.State
		event      string
		want       session.State
	}{
		{"canceled", idle, session.Working, "UserPromptSubmit", session.Stopped},
		{"canceled before Blip's hook had started", claudeFile(claudeSession, "idle", prompted, t0.Add(-10*time.Millisecond)),
			session.Working, "UserPromptSubmit", session.Stopped},
		{"still going", claudeFile(claudeSession, "busy", prompted, t0), session.Working, "UserPromptSubmit", session.Working},
		{"idle since before this prompt", claudeFile(claudeSession, "idle", prompted, t0.Add(-time.Minute)),
			session.Working, "UserPromptSubmit", session.Working},
		{"idle since before a subagent reported back", claudeFile(claudeSession, "idle", t0.Add(-time.Hour), t0.Add(-time.Minute)),
			session.Working, "UserPromptSubmit", session.Working},
		{"another session in the same claude.exe", claudeFile("another", "idle", prompted, after),
			session.Working, "UserPromptSubmit", session.Working},
		{"subagents running after a reply", idle, session.Working, "Stop", session.Working},
		{"a tool ran", idle, session.Working, "PostToolUse", session.Working},
		{"a prompt is open", idle, session.Needs, "UserPromptSubmit", session.Needs},
		{"done", idle, session.Done, "Stop", session.Done},
		{"no file", "", session.Working, "UserPromptSubmit", session.Working},
		{"not JSON", "{", session.Working, "UserPromptSubmit", session.Working},
		{"no status in it", `{"pid":4242,"sessionId":"` + claudeSession + `"}`, session.Working, "UserPromptSubmit", session.Working},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config, dir := t.TempDir(), t.TempDir()
			if tt.file != "" {
				writeClaudeFile(t, config, tt.file)
			}
			s := session.Status{SessionID: claudeSession, State: tt.state, Event: tt.event, ClaudePID: 4242, Updated: t0,
				TranscriptPath: filepath.Join(config, "projects", "C--work", claudeSession+".jsonl")}
			if err := session.Write(dir, s); err != nil {
				t.Fatal(err)
			}
			r := Reader{Dir: dir}
			if got := r.Entries(); len(got) != 1 || got[0].State != tt.want {
				t.Errorf("got %+v, want %q", got, tt.want)
			}
		})
	}
}

// A real file, from a prompt canceled during a slow hook.
func TestCanceledPromptCaptured(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "claude-session-idle.json"))
	if err != nil {
		t.Fatal(err)
	}
	config := t.TempDir()
	writeClaudeFile(t, config, string(data))
	s := session.Status{SessionID: claudeSession, State: session.Working, Event: "UserPromptSubmit", ClaudePID: 4242,
		Updated:        time.UnixMilli(1797928386475).Add(22 * time.Millisecond),
		TranscriptPath: filepath.Join(config, "projects", "C--work", claudeSession+".jsonl")}
	if !promptCanceled(s) {
		t.Error("not seen as canceled")
	}
}

// A history path that isn't in Claude Code's folders leads nowhere.
func TestClaudeFilePath(t *testing.T) {
	for path, want := range map[string]string{
		`C:\Users\dev\.claude\projects\C--work\x.jsonl`: `C:\Users\dev\.claude\sessions\4242.json`,
		`C:\work\x.jsonl`: "",
		"":                "",
	} {
		if got := claudeSessionPath(session.Status{TranscriptPath: path, ClaudePID: 4242}); got != want {
			t.Errorf("%q: %q, want %q", path, got, want)
		}
	}
	if got := claudeSessionPath(session.Status{TranscriptPath: `C:\c\projects\p\x.jsonl`}); got != "" {
		t.Errorf("no process ID: %q", got)
	}
	inWSL := session.Status{TranscriptPath: "/home/dev/.claude/projects/p/x.jsonl", ClaudePID: 4242, WSL: "Ubuntu"}
	if got := claudeSessionPath(inWSL); got != "" {
		t.Errorf("in WSL: %q", got)
	}
}

func writeClaudeFile(t *testing.T, config, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(config, "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "sessions", "4242.json"), []byte(strings.TrimSpace(contents)), 0o644); err != nil {
		t.Fatal(err)
	}
}
