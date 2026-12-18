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
	"time"
)

// State is a session's status as the hook last saw it.
type State string

// The states the hook writes, plus Stopped.
const (
	Ready   State = "ready"   // session started, no prompt yet
	Working State = "working" // a prompt is running
	Needs   State = "needs"   // waiting on the user: permission, a question, a plan
	Done    State = "done"    // Claude finished its reply

	// Stopped means the user pressed Esc. Claude Code sends no event for
	// that, so the hook never writes it: the tray works it out from the
	// history file.
	Stopped State = "stopped"
)

// AUDIT_0033: has unused parts (see docs/audit.md)

// Status is one status file's contents.
type Status struct {
	SessionID      string    `json:"sessionId"`
	State          State     `json:"state"`
	Event          string    `json:"event"`            // the hook event that set State
	Detail         string    `json:"detail,omitempty"` // e.g. what permission is being asked for
	Cwd            string    `json:"cwd"`
	TranscriptPath string    `json:"transcriptPath"`
	ClaudePID      uint32    `json:"claudePid,omitempty"`
	ClaudeStarted  time.Time `json:"claudeStarted,omitzero"`
	Updated        time.Time `json:"updated"`
}

// Dir is where status files live: %LOCALAPPDATA%\Blip\sessions.
func Dir() string {
	// AUDIT_0009: a missing environment variable makes this a relative path (see docs/audit.md)
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Blip", "sessions")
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

// Path is the status file for a session.
func Path(dir, id string) string {
	return filepath.Join(dir, id+".json")
}

// AUDIT_0017: a copy of code or a name in another package; nothing checks they match (see docs/audit.md)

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
	// AUDIT_0025: never removed (see docs/audit.md)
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
	if err := renameRetry(tmp.Name(), Path(dir, s.SessionID)); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// AUDIT_0011: 20 ms of retries is not always enough when hooks run at the same time (see docs/audit.md)

// renameRetry renames, retrying briefly: on Windows a rename fails if another
// process (the tray) happens to have the target open at that moment.
func renameRetry(from, to string) error {
	var err error
	for i := 0; i < 10; i++ {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(2 * time.Millisecond)
	}
	return err
}

// Remove deletes a session's status file. A file that's already gone is fine.
func Remove(dir, id string) error {
	if !ValidID(id) {
		return fmt.Errorf("invalid session id %q", id)
	}
	err := os.Remove(Path(dir, id))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Read loads one session's status file.
func Read(dir, id string) (Status, error) {
	var s Status
	data, err := os.ReadFile(Path(dir, id))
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
		s, err := Read(dir, name[:len(name)-len(".json")])
		if err != nil || !ValidID(s.SessionID) {
			continue
		}
		all = append(all, s)
	}
	return all
}
