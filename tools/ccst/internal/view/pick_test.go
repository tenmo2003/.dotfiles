package view

import (
	"strings"
	"testing"
	"time"

	"ccst/internal/session"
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
