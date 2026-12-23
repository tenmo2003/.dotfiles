package view

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"ccst/internal/session"
)

func sidebarSessions(n int) []session.Session {
	var out []session.Session
	for i := range n {
		out = append(out, session.Session{Title: fmt.Sprintf("task-%02d", i),
			Pane: session.Pane{ID: fmt.Sprintf("%%%d", i), Session: fmt.Sprintf("home-%02d", i)}})
	}
	return out
}

func TestSidebarMapsLinesToSessions(t *testing.T) {
	var b Sidebar
	c := SidebarContent{Sessions: sidebarSessions(3), Shown: map[string]bool{"%1": true}, Cursor: 2, Layout: "grid", Height: 20}
	lines, owner := b.Render(c, time.Now(), Style{Width: 38})

	if len(lines) != 20 || len(owner) != 20 {
		t.Fatalf("got %d lines and %d owners, want 20 of each", len(lines), len(owner))
	}
	for i, l := range lines {
		if width(l) > 38 {
			t.Errorf("line %q is wider than the sidebar", l)
		}
		isTask := strings.Contains(l, "task-")
		if isHome := strings.Contains(l, "home-"); (isTask || isHome) != (owner[i] != NoRow) {
			t.Errorf("line %q belongs to %d", l, owner[i])
		}
		if owner[i] != NoRow && !strings.Contains(l, fmt.Sprintf("-%02d", owner[i])) {
			t.Errorf("line %q belongs to %d", l, owner[i])
		}
		if isTask && strings.Contains(l, icons().shown) != (owner[i] == 1) {
			t.Errorf("only the shown session is ticked: %q", l)
		}
		if (owner[i] == NoRow) && strings.Contains(l, "▌") {
			t.Errorf("marker outside a session: %q", l)
		}
		if isTask && strings.Contains(l, "▌") != (owner[i] == 2) {
			t.Errorf("only the current session is marked: %q", l)
		}
	}
}

func TestSidebarKeepsTheCursorInView(t *testing.T) {
	var b Sidebar
	c := SidebarContent{Sessions: sidebarSessions(40), Height: 16}
	for _, cursor := range []int{0, 5, 39, 20, 0} {
		c.Cursor = cursor
		lines, _ := b.Render(c, time.Now(), Style{Width: 38})
		all := strings.Join(lines, "\n")
		for _, part := range []string{"task", "home"} {
			if !strings.Contains(all, fmt.Sprintf("%s-%02d", part, cursor)) {
				t.Errorf("%s of row %d is out of view:\n%s", part, cursor, all)
			}
		}
	}
}

func TestSidebarFillsAWindowThatGrew(t *testing.T) {
	var b Sidebar
	c := SidebarContent{Sessions: sidebarSessions(40), Cursor: 39, Height: 16}
	b.Render(c, time.Now(), Style{Width: 38})
	c.Height = 40
	lines, _ := b.Render(c, time.Now(), Style{Width: 38})
	if got := strings.Count(strings.Join(lines, "\n"), "task-"); got < 10 {
		t.Errorf("%d sessions visible after growing, want the space filled", got)
	}
}

func TestSidebarMarksBothLinesOfTheCurrentRow(t *testing.T) {
	var b Sidebar
	lines, owner := b.Render(SidebarContent{Sessions: sidebarSessions(3), Cursor: 1, Height: 20}, time.Now(), Style{Width: 38})
	for i, l := range lines {
		if strings.HasPrefix(l, "▌") != (owner[i] == 1) {
			t.Errorf("marker is wrong on %q", l)
		}
	}
}

func TestSidebarHighlightsTheWholeCurrentRow(t *testing.T) {
	var b Sidebar
	st := Style{Width: 38, Color: true}
	lines, owner := b.Render(SidebarContent{Sessions: sidebarSessions(3), Cursor: 1, Height: 24}, time.Now(), st)
	for i, l := range lines {
		current := owner[i] == 1
		if strings.HasPrefix(l, onBlack) != current {
			t.Errorf("highlight is wrong on %q", l)
		}
		if !current {
			continue
		}
		if got := width(stripANSI(l)); got != 38 {
			t.Errorf("highlight is %d columns wide, want 38: %q", got, l)
		}
		inner := strings.TrimSuffix(l, reset)
		if strings.Count(inner, reset) != strings.Count(inner, reset+onBlack) {
			t.Errorf("a colour reset ends the highlight early: %q", l)
		}
	}
}

func TestSidebarSeparatesSessions(t *testing.T) {
	var b Sidebar
	_, owner := b.Render(SidebarContent{Sessions: sidebarSessions(3), Height: 24}, time.Now(), Style{Width: 38})
	for i := 1; i < len(owner); i++ {
		if owner[i-1] != NoRow && owner[i] != NoRow && owner[i-1] != owner[i] {
			t.Errorf("sessions %d and %d touch at line %d", owner[i-1], owner[i], i)
		}
	}
}

func TestLayoutTabsMarkTheCurrentOne(t *testing.T) {
	got := layoutTabs([]string{"grid", "cols"}, "cols", Style{Color: true})
	if !strings.Contains(got, inverse+bold+" cols ") || strings.Contains(got, inverse+bold+" grid ") {
		t.Errorf("layoutTabs = %q, want only cols marked", got)
	}
	if got := layoutTabs([]string{"grid", "cols"}, "cols", Style{}); got != " grid [cols]" {
		t.Errorf("without colour layoutTabs = %q, want cols in brackets", got)
	}
}

func TestPanelTitleFallsBackInOrder(t *testing.T) {
	for want, s := range map[string]session.Session{
		"title":          {Title: "title", LastPrompt: "prompt", Name: "name"},
		"prompt":         {Title: " \n", LastPrompt: "prompt", Name: "name"},
		"name":           {Name: "name"},
		"two lines":      {Title: "two\n\x1blines"},
		"(no title yet)": {},
	} {
		if got := PanelTitle(s); got != want {
			t.Errorf("PanelTitle(%+v) = %q, want %q", s, got, want)
		}
	}
	if got := width(PanelTitle(session.Session{LastPrompt: strings.Repeat("x", 20000)})); got > maxTitle {
		t.Errorf("a long prompt gives a title %d columns wide, want at most %d", got, maxTitle)
	}
}

func TestSidebarClipsLongTitles(t *testing.T) {
	row := sidebarRow(session.Session{Title: strings.Repeat("x", 200)}, true, false, time.Now(), Style{Width: 38})
	if got := width(row[0]); got > 38 {
		t.Errorf("row is %d columns wide, want at most 38: %q", got, row[0])
	}
}
