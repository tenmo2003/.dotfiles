package agent

import (
	"fmt"
	"strings"
	"testing"
)

func TestCodexEvent(t *testing.T) {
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
	} {
		body := fmt.Sprintf(`{"hook_event_name":%q,"session_id":"s","cwd":"/p"%s}`, c.event, c.extra)
		e, ok, err := CodexEvent(strings.NewReader(body))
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
	if _, _, err := CodexEvent(strings.NewReader("nope")); err == nil {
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
		if got := CodexHeadless(strings.Fields(line)); got != want {
			t.Errorf("CodexHeadless(%q) = %v", line, got)
		}
	}
}
