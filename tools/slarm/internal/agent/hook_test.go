package agent

import (
	"fmt"
	"strings"
	"testing"
)

func TestHookEvent(t *testing.T) {
	for _, c := range []struct {
		event, extra string
		want         Status
	}{
		{"SessionStart", `,"source":"startup"`, Idle},
		{"SessionStart", `,"source":"compact"`, ""},
		{"UserPromptSubmit", `,"prompt":"fix it"`, Running},
		{"PreToolUse", "", Running},
		{"PermissionRequest", "", Waiting},
		{"PostToolUse", "", Running},
		{"Stop", "", Idle},
		{"Interrupt", "", Idle},
		{"SessionEnd", "", Ended},
		{"SubagentStop", "", ""},
		{"UserPromptSubmit", `,"prompt":"fix it","source":{"session_id":"x"}`, Running},
		{"Notification", `,"notification_type":"auth_success"`, ""},
		{"PostToolUseFailure", "", Running},
		{"StopFailure", "", Idle},
		{"Notification", `,"notification_type":"idle_prompt"`, Idle},
		{"Notification", `,"notification_type":"permission_prompt"`, ""},
	} {
		body := fmt.Sprintf(`{"hook_event_name":%q,"session_id":"s","cwd":"/p"%s}`, c.event, c.extra)
		e, ok, err := HookEvent(strings.NewReader(body))
		if err != nil || ok != (c.want != "") || e.Status != c.want {
			t.Errorf("%s%s = %+v, %v, %v, want %q", c.event, c.extra, e, ok, err, c.want)
		}
		if ok && (e.SessionID != "s" || e.Cwd != "/p") {
			t.Errorf("%s lost the session: %+v", c.event, e)
		}
		if (e.Prompt == "fix it") != (c.event == "UserPromptSubmit") {
			t.Errorf("%s has prompt %q", c.event, e.Prompt)
		}
	}
	if _, _, err := HookEvent(strings.NewReader("nope")); err == nil {
		t.Error("bad input gave no error")
	}
}

func TestCodexHeadless(t *testing.T) {
	for line, want := range map[string]bool{
		"codex":                     false,
		"codex resume --last":       false,
		"codex exec fix":            true,
		"codex -m gpt exec fix":     true,
		"/usr/bin/codex app-server": true,
		"codex e fix":               true,
		"codex review":              true,
		"codex mcp-server":          true,
		"codex -m e":                false,
		"codex -p review":           false,
		"exec":                      false,
		"":                          false,
	} {
		if got := Headless(Codex, strings.Fields(line)); got != want {
			t.Errorf("Headless(%q) = %v", line, got)
		}
	}
}

func TestQwenHeadless(t *testing.T) {
	for line, want := range map[string]bool{
		"qwen": false, "qwen --resume x": false, "qwen -p hi": true, "qwen -m x --prompt hi": true, "qwen --acp": true,
		"qwen serve": true, "qwen fix": true, "qwen --prompt=fix": true, "qwen --acp=true": true, "qwen -i serve": false,
	} {
		if got := Headless(Qwen, strings.Fields(line)); got != want {
			t.Errorf("Headless(%q) = %v", line, got)
		}
	}
}

func TestAContinuedConversationIsResumed(t *testing.T) {
	for source, want := range map[string]bool{"startup": false, "clear": false, "resume": true, "fork": true, "branch": true} {
		e, ok, err := HookEvent(strings.NewReader(`{"hook_event_name":"SessionStart","source":"` + source + `"}`))
		if err != nil || !ok || e.Resumed != want {
			t.Errorf("%s = %+v, %v, %v", source, e, ok, err)
		}
	}
}

func TestSubagentsAreRecognised(t *testing.T) {
	e, _, _ := HookEvent(strings.NewReader(`{"hook_event_name":"PreToolUse","agent_id":"kid"}`))
	if !e.Subagent {
		t.Errorf("event = %+v", e)
	}
}
