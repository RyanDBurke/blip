package hook

import (
	"bytes"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"slices"
	"time"

	"github.com/RyanDBurke/blip/internal/session"
)

// track updates s's list of open prompts for an event whose hook started at
// the given time. Events can arrive out of order, so one only takes away
// prompts older than itself, and a prompt that was over before its own hook
// got here isn't added.
func track(s *session.Status, e Event, at time.Time) {
	switch e.HookEventName {
	case "PermissionRequest":
		if asksUser(e.ToolName) {
			openQuestion(s, e, at)
		} else {
			open(s, session.Prompt{Agent: e.AgentID, Tool: e.ToolName, Input: e.InputHash, At: at})
		}
	case "PreToolUse":
		openQuestion(s, e, at)
	case "Notification":
		// It doesn't say which tool or agent. Usually the prompt's own
		// PermissionRequest came first; a sandboxed command's network prompt
		// doesn't send one.
		if e.NotificationType == "elicitation_dialog" || len(s.Waiting) == 0 {
			open(s, session.Prompt{At: at})
		}
	case "PostToolUse", "PostToolUseFailure":
		p := session.Prompt{Agent: e.AgentID, Tool: e.ToolName, Input: e.InputHash, At: at}
		if asksUser(e.ToolName) {
			p.Input = ""
		}
		closeOne(s, p)
		closeUnknown(s, at)
	case "PostToolBatch":
		closeAgent(s, e.AgentID, at)
	case "UserPromptSubmit", "Interrupt", "StopFailure":
		// Subagents carry on, so theirs stay open. (UserPromptSubmit is also
		// sent when a background subagent reports back.)
		closeAgent(s, "", at)
	case "Stop":
		closeAgent(s, "", at)
		if !e.agentsRunning() {
			closeAll(s, at)
		}
	case "SessionStart":
		closeAll(s, at)
	}
}

// asksUser reports whether a tool's whole job is to ask the user something.
func asksUser(tool string) bool {
	return tool == "AskUserQuestion" || tool == "ExitPlanMode"
}

// everyAgent is the key in Status.Closed for closeAll.
const everyAgent = "*"

// open adds a prompt, unless its agent's prompts were closed since.
func open(s *session.Status, p session.Prompt) {
	if s.Closed[p.Agent].After(p.At) || s.Closed[everyAgent].After(p.At) {
		return
	}
	s.Waiting = append(s.Waiting, p)
}

// openQuestion adds a question or plan. Both PreToolUse and PermissionRequest
// are sent for it, in either order here, so it's added only once. Its input
// changes once it's answered (the answer is added), so that's left out.
func openQuestion(s *session.Status, e Event, at time.Time) {
	if !slices.ContainsFunc(s.Waiting, func(w session.Prompt) bool { return w.Agent == e.AgentID && w.Tool == e.ToolName }) {
		open(s, session.Prompt{Agent: e.AgentID, Tool: e.ToolName, At: at})
	}
}

// closeOne removes one prompt like p that's no newer than it. Two identical
// tool calls can both be waiting, and each finishes by itself.
func closeOne(s *session.Status, p session.Prompt) {
	i := slices.IndexFunc(s.Waiting, func(w session.Prompt) bool {
		return w.Agent == p.Agent && w.Tool == p.Tool && w.Input == p.Input && !w.At.After(p.At)
	})
	if i >= 0 {
		s.Waiting = slices.Delete(s.Waiting, i, i+1)
	}
}

// closeUnknown removes prompts known only from a Notification. Nothing says
// when one is answered, so any tool finishing counts.
func closeUnknown(s *session.Status, at time.Time) {
	s.Waiting = slices.DeleteFunc(s.Waiting, func(w session.Prompt) bool {
		return w.Tool == "" && !w.At.After(at)
	})
}

// closeAgent removes all of an agent's prompts ("" is the main conversation).
func closeAgent(s *session.Status, agent string, at time.Time) {
	s.Waiting = slices.DeleteFunc(s.Waiting, func(w session.Prompt) bool {
		return w.Agent == agent && !w.At.After(at)
	})
	closeUnknown(s, at)
	if s.Closed == nil {
		s.Closed = map[string]time.Time{}
	}
	if at.After(s.Closed[agent]) {
		s.Closed[agent] = at.UTC()
	}
}

// closeAll removes every prompt, and forgets the agents, which are finished.
func closeAll(s *session.Status, at time.Time) {
	s.Waiting = slices.DeleteFunc(s.Waiting, func(w session.Prompt) bool { return !w.At.After(at) })
	for agent, closed := range s.Closed {
		if !closed.After(at) {
			delete(s.Closed, agent)
		}
	}
	closeAgent(s, everyAgent, at)
}

// hashInput is a short fingerprint of a tool's input, to match a prompt with
// the tool that finishes. The input itself may be private, so it's not saved.
func hashInput(input json.RawMessage) string {
	var b bytes.Buffer
	if json.Compact(&b, input) != nil {
		return ""
	}
	h := fnv.New64a()
	h.Write(b.Bytes())
	return fmt.Sprintf("%016x", h.Sum64())
}
