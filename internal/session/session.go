// Package session reads and writes Blip's status files: one small JSON file
// per Claude Code session, in %LOCALAPPDATA%\Blip\sessions. The hook writes
// them; the tray reads them.
package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/RyanDBurke/blip/internal/home"
)

// State is a session's status as the hook last saw it.
type State string

// The states.
const (
	Ready   State = "ready"   // session started, no prompt yet
	Working State = "working" // a prompt is running
	Needs   State = "needs"   // waiting on the user: permission, a question, a plan
	Done    State = "done"    // Claude finished its reply
	Failed  State = "failed"  // an API error ended the turn; Claude Code has stopped retrying
	Stopped State = "stopped" // the user pressed Esc
)

// Issue #60: has unused parts

// Status is one status file's contents.
type Status struct {
	SessionID      string    `json:"sessionId"`
	State          State     `json:"state"`
	Event          string    `json:"event"`              // the hook event that set State
	PromptID       string    `json:"promptId,omitempty"` // which of the user's prompts Event belongs to
	Detail         string    `json:"detail,omitempty"`   // e.g. what permission is being asked for
	Cwd            string    `json:"cwd"`
	TranscriptPath string    `json:"transcriptPath"`
	ClaudePID      uint32    `json:"claudePid,omitempty"` // the session's claude.exe, or in WSL the wsl.exe it runs under
	ClaudeStarted  time.Time `json:"claudeStarted,omitzero"`
	ClaudeAt       time.Time `json:"claudeAt,omitzero"` // when the event that tied the session to this claude.exe started
	Updated        time.Time `json:"updated"`           // when the event's blip.exe started, which orders events
	WSL            string    `json:"wsl,omitempty"`     // the WSL distro it runs in; "" if it's not in WSL
	// AppSession is the Claude desktop app's own ID for the session, which its
	// links use; "" if the session isn't in the app.
	AppSession string `json:"appSession,omitempty"`

	// Waiting is every prompt still open; State is Needs while there are any.
	Waiting []Prompt `json:"waiting,omitempty"`
	// Closed is when each agent's prompts were last closed all at once, so a
	// prompt whose hook finishes late isn't added after it's over.
	Closed map[string]time.Time `json:"closed,omitempty"`

	// TrayFailed means the tray couldn't start and this session has logged it.
	TrayFailed bool `json:"trayFailed,omitempty"`
}

// Prompt is something Claude is waiting for the user to answer.
type Prompt struct {
	Agent string    `json:"agent,omitempty"` // the subagent asking; "" is the main conversation
	Tool  string    `json:"tool,omitempty"`  // "" if unknown
	Input string    `json:"input,omitempty"` // a hash of the tool's input
	At    time.Time `json:"at"`              // when the event's blip.exe started
}

// Dir is where status files live: %LOCALAPPDATA%\Blip\sessions.
func Dir() (string, error) {
	dir, err := home.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "sessions"), nil
}

// ValidID reports whether id is safe to use as a file name. Claude Code's
// session IDs are UUIDs; anything else is rejected rather than risk writing
// outside the folder.
func ValidID(id string) bool {
	if id == "" || len(id) > 100 {
		return false
	}
	for _, r := range id {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_'
		if !ok {
			return false
		}
	}
	return true
}

// ValidAppSession reports whether id can be the Claude desktop app's ID for a
// session: "local_" and a UUID. It goes into a link that Windows opens, so
// nothing else is accepted.
func ValidAppSession(id string) bool {
	uuid, ok := strings.CutPrefix(id, "local_")
	return ok && ValidID(uuid) && !strings.Contains(uuid, "_")
}

// ValidDistro reports whether name can be a WSL distro's. It becomes a folder
// in a path, \\wsl.localhost\<name>, so it mustn't lead anywhere else.
func ValidDistro(name string) bool {
	return name != "" && len(name) <= 255 && name != "." && name != ".." &&
		!strings.ContainsAny(name, `\/:*?"<>|`) && !strings.ContainsFunc(name, unicode.IsControl)
}

// Path is the status file for a session.
func Path(dir, id string) string {
	return filepath.Join(dir, id+".json")
}

// Issue #60: a copy of code or a name in another package; nothing checks they match

// Write saves s as its session's status file, atomically: it writes a temp
// file in the same folder, then renames it over the old file, so a reader
// never sees a half-written file.
func Write(dir string, s Status) error {
	if !ValidID(s.SessionID) {
		return fmt.Errorf("invalid session id %q", s.SessionID)
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, s.SessionID+".*.tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	err = retry(changeRetry, func() error { return os.Rename(tmp.Name(), Path(dir, s.SessionID)) })
	if err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// On Windows a file can't be replaced, deleted or sometimes even opened while
// another program is using it. The tray, other hooks and virus scanners only
// do so for a moment, so Blip tries again for this long.
const (
	changeRetry = 500 * time.Millisecond
	readRetry   = 20 * time.Millisecond // short: the other sessions' dots wait for it
)

// retry runs op until it works or limit has passed, waiting a little longer
// each time. A missing file is an answer, not a reason to try again.
func retry(limit time.Duration, op func() error) error {
	end := time.Now().Add(limit)
	for wait := time.Millisecond; ; wait = min(wait*2, 16*time.Millisecond) {
		err := op()
		if err == nil || errors.Is(err, os.ErrNotExist) || time.Now().After(end) {
			return err
		}
		time.Sleep(wait)
	}
}

// Remove deletes a session's status file. A file that's already gone is fine.
func Remove(dir, id string) error {
	if !ValidID(id) {
		return fmt.Errorf("invalid session id %q", id)
	}
	err := retry(changeRetry, func() error { return os.Remove(Path(dir, id)) })
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Read loads one session's status file.
func Read(dir, id string) (Status, error) {
	var s Status
	var data []byte
	err := retry(readRetry, func() (err error) {
		data, err = os.ReadFile(Path(dir, id))
		return err
	})
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return s, fmt.Errorf("status file %s: %w", id, err)
	}
	return s, nil
}

// ReadAll loads every status file in dir. Files that can't be read or parsed
// (say, one being replaced right now) are skipped; the next read catches up.
// So are files not named after their session, such as a copy someone made: it
// would show the session twice, and deleting it by ID would delete the real one.
func ReadAll(dir string) []Status {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var all []Status
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || filepath.Ext(name) != ".json" {
			continue // includes the hook's *.tmp files
		}
		id := name[:len(name)-len(".json")]
		s, err := Read(dir, id)
		if err != nil || !ValidID(id) || s.SessionID != id {
			continue
		}
		all = append(all, s)
	}
	return all
}
