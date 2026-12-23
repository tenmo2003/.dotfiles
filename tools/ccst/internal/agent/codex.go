package agent

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
)

const Codex = "codex"

func CodexHeadless(args []string) bool {
	if len(args) < 2 {
		return false
	}
	return slices.Contains([]string{"exec", "e", "review", "app-server", "mcp-server"}, args[1]) ||
		slices.Contains(args[2:], "exec")
}

// CodexEvent translates what Codex gives its hooks on stdin; ok is false for an event that says
// nothing about the session's state.
func CodexEvent(payload io.Reader) (e Event, ok bool, err error) {
	var in struct {
		Event     string `json:"hook_event_name"`
		SessionID string `json:"session_id"`
		Cwd       string `json:"cwd"`
		Source    string `json:"source"`
		Prompt    string `json:"prompt"`
	}
	if err := json.NewDecoder(payload).Decode(&in); err != nil {
		return Event{}, false, fmt.Errorf("reading the codex hook input: %w", err)
	}
	e = Event{SessionID: in.SessionID, Cwd: in.Cwd}
	switch in.Event {
	case "SessionStart":
		if in.Source == "compact" {
			return Event{}, false, nil
		}
		e.Status, e.Resumed = Idle, in.Source == "resume" || in.Source == "fork"
	case "UserPromptSubmit":
		e.Status, e.Prompt = Running, in.Prompt
	case "PreToolUse", "PostToolUse":
		e.Status = Running
	case "PermissionRequest":
		e.Status = Waiting
	case "Stop", "Interrupt":
		e.Status = Idle
	case "SessionEnd":
		e.Status = Ended
	default:
		return Event{}, false, nil
	}
	return e, true, nil
}
