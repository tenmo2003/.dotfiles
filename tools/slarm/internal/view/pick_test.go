package view

import (
	"strings"
	"testing"
	"time"

	"slarm/internal/session"
)

func TestPickListHeaderThenNewestFirst(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	all := []session.Session{
		{Name: "old", Title: "t", Since: now.Add(-time.Hour), Pane: session.Pane{ID: "%1", Session: "a"}},
		{Name: "new", Title: "t", Since: now.Add(-time.Minute), Pane: session.Pane{ID: "%2", Session: "b"}},
		{Name: "outside"},
		{Name: "blank", Pane: session.Pane{ID: "%3", Session: "c"}},
		{Name: "busy-blank", State: session.Running, Pane: session.Pane{ID: "%4", Session: "c"}},
	}
	lines, ok := PickList(all, now, Style{})
	if !ok || len(lines) != 4 {
		t.Fatalf("ok=%v lines=%q", ok, lines)
	}
	if !strings.HasPrefix(lines[0], "\t") {
		t.Errorf("header must start with an empty pane field: %q", lines[0])
	}
	var ids []string
	for _, l := range lines[1:] {
		id, _, _ := strings.Cut(l, "\t")
		ids = append(ids, id)
	}
	if got := strings.Join(ids, ","); got != "%4,%2,%1" && got != "%2,%1,%4" {
		t.Errorf("blank idle %%3 must be hidden and the rest newest first, got %s", got)
	}
}

func TestPickListEmptyWithoutTmuxSessions(t *testing.T) {
	if _, ok := PickList([]session.Session{{Name: "x"}}, time.Now(), Style{}); ok {
		t.Fatal("expected ok=false")
	}
}

func TestPickListShowsUnreadFirstAsDone(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	all := []session.Session{
		{Name: "newer", Title: "t", Since: now.Add(-time.Minute), Pane: session.Pane{ID: "%1", Session: "a"}},
		{Name: "older-unread", Title: "t", Unread: true, Since: now.Add(-time.Hour), Pane: session.Pane{ID: "%2", Session: "a"}},
	}
	lines, ok := PickList(all, now, Style{})
	if !ok || len(lines) != 3 {
		t.Fatalf("ok=%v lines=%q", ok, lines)
	}
	if !strings.HasPrefix(lines[1], "%2\t") || !strings.Contains(lines[1], icons().done+" done") {
		t.Errorf("unread session must lead and read done: %q", lines[1])
	}
	if strings.Contains(lines[2], "done") {
		t.Errorf("seen session must stay idle: %q", lines[2])
	}
	if !strings.Contains(lines[0], "1 done") || !strings.Contains(lines[0], "1 idle") {
		t.Errorf("summary must split done from idle: %q", lines[0])
	}
}

func TestPickListNamesTheTmuxSession(t *testing.T) {
	all := []session.Session{{Title: "x", Pane: session.Pane{ID: "%1", Session: "home", WindowName: "window"}}}
	lines, ok := PickList(all, time.Now(), Style{})
	if !ok || !strings.HasPrefix(lines[1], "%1\thome ") {
		t.Errorf("PickList = %q, %v", lines, ok)
	}
}
