package view

import (
	"strings"
	"testing"
	"time"

	"slarm/internal/session"
)

func TestOtherAgentsAreNamed(t *testing.T) {
	now := time.Now()
	st := Style{Width: 100}
	render := func(s session.Session) map[string]string {
		var bar Sidebar
		lines, _ := bar.Render(SidebarContent{Sessions: []session.Session{s}, Listed: []session.Session{s}, Height: 30}, now, Style{Width: 40})
		pick, _ := PickList([]session.Session{s}, now, st)
		return map[string]string{
			"list":    strings.Join(card(s, now, 100, st), "\n"),
			"pick":    strings.Join(pick, "\n"),
			"sidebar": strings.Join(lines, "\n"),
		}
	}
	s := session.Session{Title: "Fix login", Cwd: "/p", Pane: session.Pane{ID: "%1", Session: "work"}}
	for where, text := range render(s) {
		if strings.Contains(text, "codex") || strings.Contains(text, "work ·") {
			t.Errorf("%s names an agent for Claude Code:\n%s", where, text)
		}
	}
	s.Agent = "codex"
	for where, text := range render(s) {
		if !strings.Contains(text, "codex") {
			t.Errorf("%s does not name codex:\n%s", where, text)
		}
	}
	if !s.Matches("codex login") {
		t.Error("the filter does not find the agent's name")
	}
}
