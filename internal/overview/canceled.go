package overview

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/RyanDBurke/blip/internal/session"
)

// canceledSlack is how much earlier than Blip's own hook Claude Code may have
// gone idle again and still mean the same prompt: with a very quick Esc, it
// can happen while blip.exe is starting.
const canceledSlack = 250 * time.Millisecond

// state is the session's saved state, with one correction: a prompt that was
// canceled before Claude started on it was stopped.
func state(s session.Status) session.State {
	if s.State == session.Working && s.Event == "UserPromptSubmit" && promptCanceled(s) {
		return session.Stopped
	}
	return s.State
}

// promptCanceled reports whether Claude Code has gone idle since the prompt
// that s was saved for. While another program's UserPromptSubmit hook runs,
// Claude Code hasn't started the turn, so Esc cancels the prompt and sends no
// event. But it keeps a file of its own for each session, which says so.
//
// The file isn't documented, so if it's missing or different, the answer is no.
func promptCanceled(s session.Status) bool {
	path := claudeSessionPath(s)
	if path == "" {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var c struct {
		SessionID       string `json:"sessionId"`
		Status          string `json:"status"`          // busy, idle or waiting (for the user)
		StatusUpdatedAt int64  `json:"statusUpdatedAt"` // when Status last changed, in Unix ms
		PromptedAt      int64  `json:"promptedAt"`      // when the user last sent a prompt, likewise
	}
	if json.Unmarshal(data, &c) != nil || c.SessionID != s.SessionID || c.Status != "idle" {
		return false
	}
	return c.StatusUpdatedAt >= c.PromptedAt &&
		time.UnixMilli(c.StatusUpdatedAt).After(s.Updated.Add(-canceledSlack))
}

// claudeSessionPath is Claude Code's own file for a session's claude.exe:
// sessions\<pid>.json in its config folder, which also holds the history file,
// as projects\<project>\<session>.jsonl. It's "" if that can't be told: in WSL,
// Claude Code names the file by its Linux process ID, which Blip doesn't know.
func claudeSessionPath(s session.Status) string {
	projects := filepath.Dir(filepath.Dir(s.TranscriptPath))
	if s.ClaudePID == 0 || s.WSL != "" || filepath.Base(projects) != "projects" {
		return ""
	}
	return filepath.Join(filepath.Dir(projects), "sessions", fmt.Sprint(s.ClaudePID, ".json"))
}
