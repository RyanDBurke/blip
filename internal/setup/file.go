package setup

import (
	"time"
)

// settingsFile is a Claude Code settings.json that Blip changes: the one on
// Windows, or one in a WSL distro.
type settingsFile interface {
	String() string // its path, as shown to the user
	read() (data []byte, exists bool, err error)
	write(data []byte) error // replaces the whole file or, on an error, nothing
	// backUp saves data as a new backup (see BackupPath) and returns its path.
	backUp(now time.Time, data []byte) (string, error)
}

// winFile is a settings file on Windows, given its path.
type winFile string

func (f winFile) String() string              { return string(f) }
func (f winFile) read() ([]byte, bool, error) { return readSettings(string(f)) }
func (f winFile) write(data []byte) error     { return WriteSettings(string(f), data) }
func (f winFile) backUp(now time.Time, data []byte) (string, error) {
	return writeBackup(string(f), now, data)
}
