package agent

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
)

const (
	Codex = "codex"
	Qwen  = "qwen"
)

func Hooked(agent string) bool { return agent == Codex || agent == Qwen }

func Headless(agent string, args []string) bool {
	if len(args) < 2 {
		return false
	}
	switch agent {
	case Codex:
		return slices.Contains([]string{"exec", "e", "review", "app-server", "mcp-server"}, args[1]) ||
			slices.Contains(args[2:], "exec")
	case Qwen:
		return !strings.HasPrefix(args[1], "-") || slices.ContainsFunc(args[1:], func(arg string) bool {
			name, _, _ := strings.Cut(arg, "=")
			return slices.Contains([]string{"-p", "--prompt", "--acp"}, name)
		})
	}
	return false
}

// SharedDaemon reports whether args are those of the process that runs the hooks of every Codex
// window, which cannot tell what window a session is in.
func SharedDaemon(agent string, args []string) bool {
	return agent == Codex && slices.Contains(args, "app-server") && slices.Contains(args, "unix://")
}

// HookEvent translates what Codex and Qwen Code give their hooks on stdin; ok is false for an
// event that says nothing about the session's state.
func HookEvent(payload io.Reader) (e Event, ok bool, err error) {
	var in struct {
		Event        string `json:"hook_event_name"`
		SessionID    string `json:"session_id"`
		AgentID      string `json:"agent_id"`
		Cwd          string `json:"cwd"`
		Source       any    `json:"source"`
		Prompt       string `json:"prompt"`
		Notification string `json:"notification_type"`
	}
	if err := json.NewDecoder(payload).Decode(&in); err != nil {
		return Event{}, false, fmt.Errorf("reading the hook input: %w", err)
	}
	e = Event{SessionID: in.SessionID, Cwd: in.Cwd, Subagent: in.AgentID != ""}
	switch in.Event {
	case "SessionStart":
		source, _ := in.Source.(string)
		if source == "compact" {
			return Event{}, false, nil
		}
		e.Status, e.Resumed = Idle, slices.Contains([]string{"resume", "fork", "branch"}, source)
	case "UserPromptSubmit":
		e.Status, e.Prompt = Running, in.Prompt
	case "PreToolUse", "PostToolUse", "PostToolUseFailure":
		e.Status = Running
	case "PermissionRequest":
		e.Status = Waiting
	case "Stop", "StopFailure", "Interrupt":
		e.Status = Idle
	case "Notification":
		if in.Notification != "idle_prompt" {
			return Event{}, false, nil
		}
		e.Status = Idle
	case "SessionEnd":
		e.Status = Ended
	default:
		return Event{}, false, nil
	}
	return e, true, nil
}
