// Package hook is `blip hook`: Claude Code runs it on each hook event, with
// the event's details as JSON on stdin. It updates that session's status file
// and makes sure the tray is running.
//
// It runs on every prompt and tool call, so it must be fast, print nothing
// and never fail in a way Claude Code notices. See docs/architecture.md.
package hook

import (
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/RyanDBurke/blip/internal/session"
)

// Event is the part of Claude Code's hook input that Blip uses. readEvent
// fills it in and ignores the other fields.
//
// Field names confirmed against real Claude Code 2.1 hook input (2026-12-16).
type Event struct {
	SessionID        string
	TranscriptPath   string
	Cwd              string
	HookEventName    string
	ToolName         string // PreToolUse, PostToolUse, PermissionRequest
	Message          string // Notification
	NotificationType string // Notification
	Source           string // SessionStart: startup, resume, clear or compact
}

// readEvent reads one hook event from r. A tool's whole output is in
// tool_response, which can be huge and which Blip doesn't need, so it stops
// there once it has everything else; rest then says there's more left in r.
func readEvent(r io.Reader) (e Event, rest bool, err error) {
	dec := json.NewDecoder(r)
	open, err := dec.Token()
	if err != nil {
		return e, false, err
	}
	if open != json.Delim('{') {
		return e, false, errors.New("not a JSON object")
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return e, false, err
		}
		var value any = new(json.RawMessage) // skipped
		switch key {
		case "session_id":
			value = &e.SessionID
		case "transcript_path":
			value = &e.TranscriptPath
		case "cwd":
			value = &e.Cwd
		case "hook_event_name":
			value = &e.HookEventName
		case "tool_name":
			value = &e.ToolName
		case "message":
			value = &e.Message
		case "notification_type":
			value = &e.NotificationType
		case "source":
			value = &e.Source
		case "tool_response":
			if e.SessionID != "" && e.TranscriptPath != "" && e.Cwd != "" && e.HookEventName != "" && e.ToolName != "" {
				return e, true, nil
			}
		}
		if err := dec.Decode(value); err != nil {
			return e, false, err
		}
	}
	_, err = dec.Token() // the closing brace; an error if the input was cut off
	return e, false, err
}

// Action is what to do with a session's status file.
type Action int

const (
	Ignore Action = iota // leave the file alone
	Write                // write the given state
	Delete               // remove the file (session ended)
)

// Issue #60: this comment is out of date

// Decide maps an event to what happens to the session's status file, and
// for Write, the new state and a short detail for the hover text.
func Decide(e Event) (Action, session.State, string) {
	// Issue #35: PostToolUseFailure and StopFailure are not handled, so the state sticks
	switch e.HookEventName {
	case "SessionStart":
		return Write, session.Ready, ""
	case "UserPromptSubmit":
		return Write, session.Working, ""
	case "PreToolUse":
		// Only tools that stop and wait for the user. The settings.json
		// matcher already filters to these; this guards against a broad one.
		switch e.ToolName {
		case "AskUserQuestion":
			return Write, session.Needs, "question"
		case "ExitPlanMode":
			return Write, session.Needs, "plan approval"
		}
		return Ignore, "", ""
	case "PermissionRequest":
		// Sent just before a permission prompt appears, so "needs you" shows at
		// once. (The permission_prompt Notification only comes ~6 s later.)
		// `blip hook` prints nothing, so Claude Code asks the user as usual.
		// Issue #34: nothing is sent on approval, so this stays until the tool finishes
		return Write, session.Needs, "permission: " + e.ToolName
	case "Notification":
		if needsUser(e) {
			return Write, session.Needs, e.Message
		}
		return Ignore, "", ""
	case "PostToolUse":
		// A tool ran, so any permission prompt or question was answered.
		// Issue #34: a parallel or subagent tool finishing also clears a prompt that is still open
		return Write, session.Working, ""
	case "Stop":
		return Write, session.Done, ""
	case "SessionEnd":
		return Delete, "", ""
	}
	return Ignore, "", ""
}

// vscodeEntrypoint is CLAUDE_CODE_ENTRYPOINT in a claude.exe started by the
// VS Code extension. One started in VS Code's terminal has "cli".
const vscodeEntrypoint = "claude-vscode"

// blankChat reports whether e is the VS Code extension starting a new chat.
// It does so as soon as its panel opens, before the user types or picks a
// recent chat, and picking one leaves the blank chat running. So it's no
// session of the user's until its first prompt. /clear starts one too.
func blankChat(e Event, entrypoint string) bool {
	return entrypoint == vscodeEntrypoint && e.HookEventName == "SessionStart" &&
		(e.Source == "startup" || e.Source == "clear")
}

// needsUser reports whether a Notification asks the user for something now,
// as opposed to an "still waiting" idle reminder.
func needsUser(e Event) bool {
	switch e.NotificationType {
	case "permission_prompt", "elicitation_dialog":
		return true
	case "":
		// Older Claude Code versions send no type; fall back to the text.
		return strings.Contains(strings.ToLower(e.Message), "permission")
	}
	return false // idle_prompt, auth_success and anything new
}
