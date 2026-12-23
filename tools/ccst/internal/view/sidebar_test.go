package view

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"ccst/internal/session"
)

func sidebarGroups(n int) []session.Group {
	g := session.Group{Name: "work"}
	for i := range n {
		g.Sessions = append(g.Sessions, session.Session{Title: fmt.Sprintf("task-%02d", i), Pane: session.Pane{ID: fmt.Sprintf("%%%d", i)}})
	}
	return []session.Group{g}
}

func TestSidebarMapsLinesToSessions(t *testing.T) {
	var b Sidebar
	c := SidebarContent{Groups: sidebarGroups(3), Shown: map[string]bool{"%1": true}, Cursor: 2, Layout: "grid", Height: 20}
	lines, owner := b.Render(c, time.Now(), Style{Width: 38})

	if len(lines) != 20 || len(owner) != 20 {
		t.Fatalf("got %d lines and %d owners, want 20 of each", len(lines), len(owner))
	}
	for i, l := range lines {
		if width(l) > 38 {
			t.Errorf("line %q is wider than the sidebar", l)
		}
		isTask := strings.Contains(l, "task-")
		if isTask != (owner[i] != NoRow) {
			t.Errorf("line %q belongs to %d", l, owner[i])
		}
		if isTask && !strings.Contains(l, fmt.Sprintf("task-%02d", owner[i])) {
			t.Errorf("line %q belongs to %d", l, owner[i])
		}
		if isTask && strings.Contains(l, "■") != (owner[i] == 1) {
			t.Errorf("only the shown session is ticked: %q", l)
		}
		if isTask && strings.Contains(l, "▌") != (owner[i] == 2) {
			t.Errorf("only the current session is marked: %q", l)
		}
	}
}

func TestSidebarKeepsTheCursorInView(t *testing.T) {
	var b Sidebar
	c := SidebarContent{Groups: sidebarGroups(40), Height: 16}
	for _, cursor := range []int{0, 5, 39, 20, 0} {
		c.Cursor = cursor
		lines, _ := b.Render(c, time.Now(), Style{Width: 38})
		all := strings.Join(lines, "\n")
		if !strings.Contains(all, fmt.Sprintf("task-%02d", cursor)) {
			t.Errorf("cursor %d is out of view:\n%s", cursor, all)
		}
		if cursor == 0 && !strings.Contains(all, "work") {
			t.Error("the first group's name must be back in view at the top")
		}
	}
}
