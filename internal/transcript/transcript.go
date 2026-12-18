// Package transcript reads what Blip needs from Claude Code's history files
// (one JSON object per line): the conversation's title, and whether it was
// interrupted with Esc.
//
// The format isn't documented, so everything here is best effort: if nothing
// is found, callers fall back to the folder name or the hook's state.
package transcript

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"sync"
)

// tailSize is how much of the end of a history file is read first. Titles are
// rewritten often during a session, so the latest is usually near the end.
const tailSize = 512 << 10

type cached struct {
	size  int64
	title string
}

// Titles caches titles by file, re-reading a file only when it has grown.
type Titles struct {
	mu    sync.Mutex
	files map[string]cached
}

// Title returns the conversation title for a history file: the latest name
// set with /rename if any, else the latest title Claude Code generated, else "".
func (t *Titles) Title(path string) string {
	if path == "" {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.files == nil {
		t.files = map[string]cached{}
	}
	if c, ok := t.files[path]; ok && c.size == info.Size() {
		return c.title
	}
	title := readTitle(path, info.Size())
	// AUDIT_0025: never removed (see docs/audit.md)
	t.files[path] = cached{size: info.Size(), title: title}
	return title
}

// readTitle scans the end of the file, then the whole file if the end had no
// title.
func readTitle(path string, size int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	if size > tailSize {
		if _, err := f.Seek(size-tailSize, io.SeekStart); err == nil {
			// AUDIT_0012: a generated title near the end hides an earlier /rename (see docs/audit.md)
			if title := scan(f, true); title != "" {
				return title
			}
		}
		f.Seek(0, io.SeekStart)
	}
	return scan(f, false)
}

// scan reads lines and returns the best title seen. If skipFirst, the first
// (probably partial) line is ignored.
func scan(r io.Reader, skipFirst bool) string {
	var custom, ai string
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 64<<20) // lines can be long
	first := true
	for sc.Scan() {
		line := sc.Bytes()
		if first && skipFirst {
			first = false
			continue
		}
		first = false
		// Cheap check before decoding: only title lines matter.
		if !bytes.Contains(line, []byte(`-title"`)) {
			continue
		}
		var l struct {
			Type        string `json:"type"`
			CustomTitle string `json:"customTitle"`
			AITitle     string `json:"aiTitle"`
		}
		if json.Unmarshal(line, &l) != nil {
			continue
		}
		switch l.Type {
		case "custom-title":
			if l.CustomTitle != "" {
				custom = l.CustomTitle
			}
		case "ai-title":
			if l.AITitle != "" {
				ai = l.AITitle
			}
		}
	}
	if custom != "" {
		return custom
	}
	return ai
}
