// Package transcript reads what Blip needs from Claude Code's history files
// (one JSON object per line): the conversation's title.
//
// The format isn't documented, so everything here is best effort: if nothing
// is found, callers fall back to the folder name.
package transcript

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"sync"
)

// maxLine is the longest line looked at. Messages can be far longer, but the
// lines that hold titles are short.
const maxLine = 64 << 10

// history is what has been read of one history file.
type history struct {
	size   int64  // the file's size when it was last read
	offset int64  // where to read on: just past the last complete line read
	custom string // the latest name set with /rename
	ai     string // the latest title Claude Code generated
}

// title is the name to show: a /rename always wins.
func (h history) title() string {
	if h.custom != "" {
		return h.custom
	}
	return h.ai
}

// Titles remembers the titles in each history file. A file is read in full
// once, since a /rename can be anywhere in it, and then only what's been added.
type Titles struct {
	mu    sync.Mutex
	files map[string]history
}

// Title returns the conversation title for a history file: the latest name
// set with /rename if any, else the latest title Claude Code generated, else "".
// If the file can't be read, it's the title already known.
func (t *Titles) Title(path string) string {
	if path == "" {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	h := t.files[path]
	info, err := os.Stat(path)
	if err != nil || info.Size() == h.size {
		return h.title()
	}
	next, err := h.readOn(path, info.Size())
	if err != nil {
		return h.title() // size is unchanged, so the next call tries again
	}
	if t.files == nil {
		t.files = map[string]history{}
	}
	t.files[path] = next
	return next.title()
}

// readOn returns h with the lines added to the file since, up to size. A last
// line that's still being written is left for the next time.
func (h history) readOn(path string, size int64) (history, error) {
	if size < h.offset {
		h = history{} // not the file read before: start again
	}
	f, err := os.Open(path)
	if err != nil {
		return h, err
	}
	defer f.Close()
	r := bufio.NewReaderSize(io.NewSectionReader(f, h.offset, size-h.offset), maxLine)
	lineSize := int64(0)
	for {
		part, err := r.ReadSlice('\n')
		lineSize += int64(len(part))
		if errors.Is(err, bufio.ErrBufferFull) {
			continue // too long for a title: skip to its end
		}
		if errors.Is(err, io.EOF) {
			h.size = size
			return h, nil
		}
		if err != nil {
			return h, err
		}
		if lineSize == int64(len(part)) { // the whole line, not the end of a long one
			h.readLine(part)
		}
		h.offset += lineSize
		lineSize = 0
	}
}

// readLine updates the titles if the line holds one.
func (h *history) readLine(line []byte) {
	// Cheap check before decoding: only title lines matter.
	if !bytes.Contains(line, []byte(`-title"`)) {
		return
	}
	var l struct {
		Type        string `json:"type"`
		CustomTitle string `json:"customTitle"`
		AITitle     string `json:"aiTitle"`
	}
	if json.Unmarshal(line, &l) != nil {
		return
	}
	switch l.Type {
	case "custom-title":
		if l.CustomTitle != "" {
			h.custom = l.CustomTitle
		}
	case "ai-title":
		if l.AITitle != "" {
			h.ai = l.AITitle
		}
	}
}
