package transcript

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// interruptTail is how much of the end of a history file is checked for an
// interrupt. The interrupt line is small and comes last, so this is plenty.
const interruptTail = 256 << 10

// interruptPrefix starts the text Claude Code writes into the history file
// when the user presses Esc (or turns down a permission prompt). Seen as
// "[Request interrupted by user]" and "[Request interrupted by user for tool use]".
const interruptPrefix = "[Request interrupted by user"

// lastTurn is what the end of a history file says: whether its last message
// is an interrupt, and when that was written.
type lastTurn struct {
	size        int64
	interrupted bool
	at          time.Time
}

// Interrupts caches each history file's last message by file size, re-reading
// a file only when it changes.
type Interrupts struct {
	mu    sync.Mutex
	files map[string]lastTurn
}

// Since reports whether the conversation in the history file at path was
// interrupted after the given time: its last message is an interrupt, written
// after since. Claude Code sends no hook event for Esc, so this is how Blip
// notices it. since is the session's last hook event, so an old interrupt
// followed by a new prompt doesn't count.
func (in *Interrupts) Since(path string, since time.Time) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.files == nil {
		in.files = map[string]lastTurn{}
	}
	last, ok := in.files[path]
	if !ok || last.size != info.Size() {
		last = readLastTurn(path, info.Size())
		// AUDIT_0025: never removed (see docs/audit.md)
		in.files[path] = last
	}
	return last.interrupted && last.at.After(since)
}

// readLastTurn reads the end of the file and looks at its last message.
func readLastTurn(path string, size int64) lastTurn {
	last := lastTurn{size: size}
	f, err := os.Open(path)
	if err != nil {
		return last
	}
	defer f.Close()
	start := max(0, size-interruptTail)
	buf := make([]byte, size-start)
	if _, err := f.ReadAt(buf, start); err != nil && err != io.EOF {
		return last
	}
	lines := bytes.Split(buf, []byte("\n"))
	if start > 0 {
		lines = lines[1:] // the first line is probably cut off
	}
	// Walk backwards to the last user or assistant message. Other lines
	// (titles, snapshots, bookkeeping) don't say anything about the turn.
	for i := len(lines) - 1; i >= 0; i-- {
		var l struct {
			Type      string    `json:"type"`
			Timestamp time.Time `json:"timestamp"`
			Message   struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if len(bytes.TrimSpace(lines[i])) == 0 || json.Unmarshal(lines[i], &l) != nil {
			continue
		}
		if l.Type != "user" && l.Type != "assistant" {
			continue
		}
		last.interrupted = l.Type == "user" && isInterrupt(l.Message.Content)
		last.at = l.Timestamp
		return last
	}
	return last
}

// isInterrupt reports whether a message's content is Claude Code's interrupt
// note. Content is either a plain string (something the user typed, never an
// interrupt) or a list of blocks; the note is a text block.
func isInterrupt(content json.RawMessage) bool {
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(content, &blocks) != nil {
		return false
	}
	for _, b := range blocks {
		if b.Type == "text" && strings.HasPrefix(b.Text, interruptPrefix) {
			return true
		}
	}
	return false
}
