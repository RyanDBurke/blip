package overview

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/RyanDBurke/blip/internal/session"
)

// canceledSlack is how much earlier than Blip's own hook Claude Code may have
// gone idle again and still mean the same prompt: with a very quick Esc, it
// can happen while blip.exe is starting.
const canceledSlack = 250 * time.Millisecond

// claudeFile is the part Blip uses of the file Claude Code keeps for each
// session. The file isn't documented, so it may be missing or different.
type claudeFile struct {
	SessionID       string `json:"sessionId"`
	Status          string `json:"status"`          // busy, waiting (for the user), idle, or shell: idle with a background shell running
	StatusUpdatedAt int64  `json:"statusUpdatedAt"` // when Status last changed, in Unix ms
	PromptedAt      int64  `json:"promptedAt"`      // when the user last sent a prompt, likewise
}

// state is the session's saved state, with two corrections for things that send
// no event: a prompt that was canceled before Claude started on it was stopped,
// and once every open prompt has been answered, Claude is working again.
func state(s session.Status) session.State {
	switch {
	case s.State == session.Working && s.Event == "UserPromptSubmit" && promptCanceled(s):
		return session.Stopped
	case s.State == session.Needs && promptsAnswered(s):
		return session.Working
	}
	return s.State
}

// promptCanceled reports whether Claude Code has gone idle since the prompt
// that s was saved for. While another program's UserPromptSubmit hook runs,
// Claude Code hasn't started the turn, so Esc cancels the prompt and sends no
// event. But its own file for the session says so. If that can't be read, the
// answer is no.
func promptCanceled(s session.Status) bool {
	c, ok := readClaudeFile(s)
	if !ok || c.Status != "idle" && c.Status != "shell" {
		return false
	}
	return c.StatusUpdatedAt >= c.PromptedAt &&
		time.UnixMilli(c.StatusUpdatedAt).After(s.Updated.Add(-canceledSlack))
}

// promptsAnswered reports whether Claude Code has gone back to work since the
// last of s's open prompts opened. Approving a permission prompt sends no event
// until the tool finishes, but Claude Code's own file for the session changes
// from waiting to busy once every prompt is answered. It's also busy just
// before a prompt opens, so the times matter. If it can't be read, the answer
// is no.
func promptsAnswered(s session.Status) bool {
	if len(s.Waiting) == 0 {
		return false
	}
	c, ok := readClaudeFile(s)
	if !ok || c.Status != "busy" {
		return false
	}
	busy := time.UnixMilli(c.StatusUpdatedAt)
	return !slices.ContainsFunc(s.Waiting, func(p session.Prompt) bool { return !busy.After(p.At) })
}

// readClaudeFile reads Claude Code's own file for a session. ok is false if it
// can't, or if the file is about another session.
func readClaudeFile(s session.Status) (c claudeFile, ok bool) {
	path := claudeSessionPath(s)
	if path == "" {
		return c, false
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &c) != nil {
		return c, false
	}
	return c, c.SessionID == s.SessionID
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
