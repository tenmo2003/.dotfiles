package view

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"slarm/internal/session"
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

func TestSidebarStatesFitWithoutMovingAnything(t *testing.T) {
	base := SidebarContent{Sessions: sidebarSessions(2), Listed: sidebarSessions(2), Layout: "grid", Height: 30}
	with := func(change func(*SidebarContent)) SidebarContent { c := base; change(&c); return c }
	for want, c := range map[string]SidebarContent{
		"space show":           base,
		"/log":                 with(func(c *SidebarContent) { c.Filter, c.Typing = "log", true }),
		"/log esc clears":      with(func(c *SidebarContent) { c.Filter = "log" }),
		"no session matches":   with(func(c *SidebarContent) { c.Filter, c.Sessions = "log", nil }),
		"go to its own window": with(func(c *SidebarContent) { c.Help = true }),
	} {
		var b Sidebar
		lines, owner := b.Render(c, time.Now(), Style{Width: 38})
		if len(lines) != 30 {
			t.Errorf("%q: %d lines, want 30", want, len(lines))
		}
		if !strings.Contains(strings.Join(lines, "\n"), want) {
			t.Errorf("%q is missing from:\n%s", want, strings.Join(lines, "\n"))
		}
		for i, l := range lines {
			if strings.HasSuffix(l, "…") {
				t.Errorf("cut off: %q", l)
			}
			if c.Help && owner[i] != NoRow {
				t.Errorf("a click on the help line %q would hit a session", l)
			}
		}
	}
}

func TestLongFilterKeepsItsEndVisible(t *testing.T) {
	line := statusLine(SidebarContent{Filter: strings.Repeat("a", 60) + "end", Typing: true}, Style{Width: 38})
	if width(line) > 38 || !strings.Contains(line, "end") {
		t.Errorf("status line = %q", line)
	}
}

func TestHelpFitsAShortTerminal(t *testing.T) {
	for _, height := range []int{23, 24, 26, 45} {
		var b Sidebar
		lines, _ := b.Render(SidebarContent{Help: true, Height: height}, time.Now(), Style{Width: 38})
		all := strings.Join(lines, "\n")
		for _, want := range []string{"down, up", "sidebar width", "any key closes this"} {
			if !strings.Contains(all, want) {
				t.Errorf("height %d: %q is cut off", height, want)
			}
		}
	}
}

func TestSummaryCountsWhatTheFilterHides(t *testing.T) {
	var b Sidebar
	hidden := []session.Session{{State: session.Waiting}, {State: session.Waiting}}
	lines, _ := b.Render(SidebarContent{Listed: hidden, Filter: "x", Height: 30}, time.Now(), Style{Width: 38})
	if !strings.Contains(lines[0], "2 waiting") {
		t.Errorf("summary = %q", lines[0])
	}
}

func TestStatusLinePrefersMessagesAndKeepsTheHint(t *testing.T) {
	st := Style{Width: 38}
	if got := statusLine(SidebarContent{Message: "failed", Filter: "x"}, st); got != " failed" {
		t.Errorf("message with a filter = %q", got)
	}
	if got := statusLine(SidebarContent{Filter: strings.Repeat("x", 60)}, st); width(got) > 38 || !strings.HasSuffix(got, "esc clears") {
		t.Errorf("long filter = %q", got)
	}
}

func TestHelpIgnoresTheListCursor(t *testing.T) {
	var b Sidebar
	lines, _ := b.Render(SidebarContent{Sessions: sidebarSessions(40), Cursor: 39, Help: true, Height: 16}, time.Now(), Style{Width: 38})
	if !strings.Contains(lines[2], "down, up") {
		t.Errorf("help starts at %q", lines[2])
	}
}
