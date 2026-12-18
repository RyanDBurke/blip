// Package hook is `blip hook`: Claude Code runs it on each hook event, with
// the event's details as JSON on stdin. It updates that session's status file
// and makes sure the tray is running.
//
// It runs on every prompt and tool call, so it must be fast, print nothing
// and never fail in a way Claude Code notices. See docs/architecture.md.
package hook

import (
	"strings"

	"github.com/RyanDBurke/blip/internal/session"
)

// Event is the part of Claude Code's hook input that Blip uses. Unknown
// fields are ignored.
//
// Field names confirmed against real Claude Code 2.1 hook input (2026-12-16).
type Event struct {
	SessionID        string `json:"session_id"`
	TranscriptPath   string `json:"transcript_path"`
	Cwd              string `json:"cwd"`
	HookEventName    string `json:"hook_event_name"`
	ToolName         string `json:"tool_name"`         // PreToolUse, PostToolUse, PermissionRequest
	Message          string `json:"message"`           // Notification
	NotificationType string `json:"notification_type"` // Notification
}

// Action is what to do with a session's status file.
type Action int

const (
	Ignore Action = iota // leave the file alone
	Write                // write the given state
	Delete               // remove the file (session ended)
)

// AUDIT_0036: this comment is out of date (see docs/audit.md)

// Decide maps an event to what happens to the session's status file, and
// for Write, the new state and a short detail for the hover text.
func Decide(e Event) (Action, session.State, string) {
	// AUDIT_0003: PostToolUseFailure and StopFailure are not handled, so the state sticks (see docs/audit.md)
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
		// AUDIT_0039: nothing is sent on approval, so this stays until the tool finishes (see docs/audit.md)
		return Write, session.Needs, "permission: " + e.ToolName
	case "Notification":
		if needsUser(e) {
			return Write, session.Needs, e.Message
		}
		return Ignore, "", ""
	case "PostToolUse":
		// A tool ran, so any permission prompt or question was answered.
		// AUDIT_0002: a parallel or subagent tool finishing also clears a prompt that is still open (see docs/audit.md)
		return Write, session.Working, ""
	case "Stop":
		return Write, session.Done, ""
	case "SessionEnd":
		return Delete, "", ""
	}
	return Ignore, "", ""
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
