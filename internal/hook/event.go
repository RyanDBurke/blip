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
	"slices"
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
	PromptID         string // which of the user's prompts it belongs to; "" if unknown
	ToolName         string // PreToolUse, PostToolUse, PostToolUseFailure, PermissionRequest
	Message          string // Notification
	NotificationType string // Notification
	Source           string // SessionStart: startup, resume, clear or compact
	AgentID          string // the subagent it's from; "" is the main conversation
	InputHash        string // for events with a ToolName: see hashInput
	Background       []Task // Stop
}

// Task is something still running in the background when Claude stops. Claude
// Code before 2.1.145 doesn't list them.
type Task struct {
	Type string `json:"type"` // e.g. subagent, workflow, shell, monitor, teammate
}

// readEvent reads one hook event from r. A tool's whole output is in
// tool_response (in tool_calls for PostToolBatch), which can be huge and which
// Blip doesn't need, so it stops there once it has everything else; rest then
// says there's more left in r.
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
		case "prompt_id":
			value = &e.PromptID
		case "tool_name":
			value = &e.ToolName
		case "message":
			value = &e.Message
		case "notification_type":
			value = &e.NotificationType
		case "source":
			value = &e.Source
		case "agent_id":
			value = &e.AgentID
		case "tool_input", "background_tasks":
			var raw json.RawMessage
			if err := dec.Decode(&raw); err != nil {
				return e, false, err
			}
			if key == "tool_input" {
				e.InputHash = hashInput(raw)
			} else if json.Unmarshal(raw, &e.Background) != nil {
				e.Background = nil // not a list Blip knows; don't lose the event
			}
			continue
		case "tool_response", "tool_calls":
			if e.SessionID != "" && e.TranscriptPath != "" && e.Cwd != "" && e.HookEventName != "" &&
				(e.ToolName != "" || key == "tool_calls") {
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
	Write                // write the given state, or Needs while a prompt is open
	Delete               // remove the file (session ended)
)

// Issue #60: this comment is out of date

// Decide maps an event to what happens to the session's status file, and
// for Write, the new state and a short detail for the hover text. The state is
// the event's own: a prompt that's still open (see track) keeps it at Needs.
func Decide(e Event) (Action, session.State, string) {
	switch e.HookEventName {
	case "SessionStart":
		if e.Source == "compact" {
			return Ignore, "", "" // the same conversation, shortened; Claude may be mid-task
		}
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
		// Nothing is sent on approval; the tray notices it by itself
		// (internal/overview/claudefile.go).
		return Write, session.Needs, "permission: " + e.ToolName
	case "Notification":
		if needsUser(e) {
			return Write, session.Needs, e.Message
		}
		return Ignore, "", ""
	case "PostToolUse", "PostToolUseFailure", "PostToolBatch":
		// PostToolBatch comes after a set of tool calls, including denied ones,
		// which send neither of the others.
		return Write, session.Working, ""
	case "Interrupt":
		// Esc, or No at a prompt.
		return Write, session.Stopped, ""
	case "StopFailure":
		// An API error ended the turn, instead of a Stop. Claude Code retries
		// first, and sends nothing while it does.
		if e.AgentID != "" {
			return Ignore, "", "" // a subagent's turn; the main one goes on
		}
		return Write, session.Failed, ""
	case "Stop":
		if e.running("subagent", "workflow") {
			return Write, session.Working, "" // they report back, then Claude carries on
		}
		return Write, session.Done, ""
	case "SessionEnd":
		return Delete, "", ""
	}
	return Ignore, "", ""
}

// running reports whether a background task of one of these types is running.
func (e Event) running(types ...string) bool {
	return slices.ContainsFunc(e.Background, func(t Task) bool { return slices.Contains(types, t.Type) })
}

// agentsRunning reports whether anything that can open a prompt of its own is
// still running in the background.
//
// Issue #105: a teammate or monitor doesn't keep the dot yellow
func (e Event) agentsRunning() bool {
	return e.running("subagent", "workflow", "teammate")
}

// CLAUDE_CODE_ENTRYPOINT in a Claude Code started by another program. One
// started in a terminal, VS Code's included, has "cli".
const (
	vscodeEntrypoint  = "claude-vscode"  // the VS Code extension
	desktopEntrypoint = "claude-desktop" // the Claude desktop app
)

// blankChat reports whether e is the VS Code extension or the desktop app
// starting a new chat. The extension does so as soon as its panel opens, before
// the user types or picks a recent chat, and picking one leaves the blank chat
// running. The app may start one early too. So it's no session of the user's
// until its first prompt. /clear starts one too.
func blankChat(e Event, entrypoint string) bool {
	return (entrypoint == vscodeEntrypoint || entrypoint == desktopEntrypoint) &&
		e.HookEventName == "SessionStart" && (e.Source == "startup" || e.Source == "clear")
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
