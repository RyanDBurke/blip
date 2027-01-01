// Package atomicfile replaces files whole, so a reader never sees a
// half-written one, and tries again while another program has the file open.
package atomicfile

import (
	"errors"
	"os"
	"path/filepath"
	"time"
)

// RetryFor is how long to keep trying to replace or delete a file. Windows
// refuses both while another program has it open, but the tray, other hooks and
// virus scanners are usually done with one in a moment.
const RetryFor = 500 * time.Millisecond

// Write saves data as the file at path, making its folder if that's missing. It
// writes a temp file in the same folder, <file name>.*.tmp, then renames it over
// the old file. If it fails, the old file is as it was.
func Write(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	err = errors.Join(werr, cerr)
	if err == nil {
		err = Retry(RetryFor, func() error { return os.Rename(tmp.Name(), path) })
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

// Retry runs op until it works or limit has passed, waiting a little longer
// each time. A missing file is an answer, not a reason to try again.
func Retry(limit time.Duration, op func() error) error {
	end := time.Now().Add(limit)
	for wait := time.Millisecond; ; wait = min(wait*2, 16*time.Millisecond) {
		err := op()
		if err == nil || errors.Is(err, os.ErrNotExist) || time.Now().After(end) {
			return err
		}
		time.Sleep(wait)
	}
}
