package setup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// MinClaude is the oldest Claude Code version Blip works with: the first with
// the Interrupt hook event.
const MinClaude = "2.1.335"

// ClaudeVersion asks the installed Claude Code for its version, e.g. "2.1.355".
// It fails if there's no claude in PATH, which is normal for someone who only
// uses the VS Code extension: that has a claude.exe of its own.
func ClaudeVersion() (string, error) {
	exe, err := exec.LookPath("claude")
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, exe, "--version")
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	c.WaitDelay = time.Second // if a program it started keeps the output open
	out, err := c.Output()
	if err != nil {
		return "", fmt.Errorf("claude --version: %w", err)
	}
	version := versionPattern.FindString(string(out))
	if version == "" {
		return "", errors.New("claude --version didn't print a version")
	}
	return version, nil
}

var versionPattern = regexp.MustCompile(`\d+\.\d+\.\d+`)

// olderVersion reports whether version a is older than b. Both are three
// numbers separated by dots, as versionPattern matches.
func olderVersion(a, b string) bool {
	var x, y [3]int
	fmt.Sscanf(a, "%d.%d.%d", &x[0], &x[1], &x[2])
	fmt.Sscanf(b, "%d.%d.%d", &y[0], &y[1], &y[2])
	for i := range x {
		if x[i] != y[i] {
			return x[i] < y[i]
		}
	}
	return false
}

// checkClaude prints a note if Claude Code is too old for Blip, or if its
// version can't be found. It never stops the install: Claude Code usually
// updates itself, and the hooks work once it has.
func (o Options) checkClaude(w io.Writer) {
	if o.ClaudeVersion == nil {
		return
	}
	version, err := o.ClaudeVersion()
	switch {
	case err != nil:
		fmt.Fprintf(w, "Note: Blip needs Claude Code %s or later, and couldn't check which version you have.\n\n", MinClaude)
	case olderVersion(version, MinClaude):
		fmt.Fprintf(w, "Note: you have Claude Code %s, and Blip needs %s or later. Until you update it (run: claude update),\n"+
			"Claude Code shows a settings warning when it starts, and Blip can't tell when you press Esc.\n\n", version, MinClaude)
	}
}
