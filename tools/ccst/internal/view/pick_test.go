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
		{Name: "old", Since: now.Add(-time.Hour), Pane: session.Pane{ID: "%1", Session: "a"}},
		{Name: "new", Since: now.Add(-time.Minute), Pane: session.Pane{ID: "%2", Session: "b"}},
		{Name: "outside"},
	}
	lines, ok := PickList(all, now, Style{})
	if !ok || len(lines) != 3 {
		t.Fatalf("ok=%v lines=%q", ok, lines)
	}
	if !strings.HasPrefix(lines[0], "\t") {
		t.Errorf("header must start with an empty pane field: %q", lines[0])
	}
	if !strings.HasPrefix(lines[1], "%2\t") || !strings.HasPrefix(lines[2], "%1\t") {
		t.Errorf("want %%2 then %%1, got %q", lines[1:])
	}
}

func TestPickListEmptyWithoutTmuxSessions(t *testing.T) {
	if _, ok := PickList([]session.Session{{Name: "x"}}, time.Now(), Style{}); ok {
		t.Fatal("expected ok=false")
	}
}
