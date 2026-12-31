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

func TestPickListRow(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	tests := map[string]struct {
		s    session.Session
		want string
	}{
		"title only":           {session.Session{Title: "Fix login"}, "Fix login"},
		"name repeats title":   {session.Session{Title: "Fix login", Name: "Fix login"}, "Fix login"},
		"name given by hand":   {session.Session{Title: "Fix login", Name: "release"}, "release  Fix login"},
		"long name":            {session.Session{Title: "Fix login", Name: strings.Repeat("n", 30)}, strings.Repeat("n", 23) + "…  Fix login"},
		"no title":             {session.Session{Name: "release", LastPrompt: "go"}, "release  › go"},
		"blank title":          {session.Session{Title: " \n", Name: "release", LastPrompt: "go"}, "release  › go"},
		"name with a newline":  {session.Session{Name: "a\nb", LastPrompt: "go"}, "a b  › go"},
		"other agent":          {session.Session{Agent: "codex", Title: "Fix login"}, "Fix login"},
		"other agent no title": {session.Session{Agent: "codex", LastPrompt: "go"}, "› go"},
	}
	for name, tt := range tests {
		tt.s.Cwd = "/p"
		tt.s.Since = now.Add(-time.Minute)
		tt.s.Pane = session.Pane{ID: "%1", Session: "home", WindowIdx: 2, PaneIdx: 1}
		lines, ok := PickList([]session.Session{tt.s}, now, Style{})
		want := "%1\thome" + strings.Repeat(" ", 16) + "  " + icons().idle + " idle     2.1    /p" + strings.Repeat(" ", 38) + "  1m    " + tt.want
		if !ok || lines[1] != want {
			t.Errorf("%s:\n got %q\nwant %q", name, lines, want)
		}
	}
}

func TestPickListColorsTheCustomName(t *testing.T) {
	s := session.Session{Name: "release", Title: "Fix login", Pane: session.Pane{ID: "%1", Session: "home"}}
	lines, ok := PickList([]session.Session{s}, time.Now(), Style{Color: true})
	if !ok || !strings.Contains(lines[1], blue+"release"+reset) {
		t.Errorf("custom name must be blue: %q", lines)
	}
}

func TestPickListAlignsTitlesWhateverTheAge(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	pane := session.Pane{ID: "%1", Session: "home"}
	var all []session.Session
	for _, age := range []time.Duration{5 * time.Second, 12 * time.Minute, 100 * 24 * time.Hour} {
		all = append(all, session.Session{Title: "Fix login", Since: now.Add(-age), Pane: pane})
	}
	all = append(all, session.Session{Title: "Fix login", Pane: pane})
	lines, _ := PickList(all, now, Style{})
	want := strings.Index(lines[1], "Fix login")
	for _, l := range lines[2:] {
		if got := strings.Index(l, "Fix login"); got != want {
			t.Errorf("title starts at %d, want %d: %q", got, want, l)
		}
	}
}

func TestPickListAlignsColumnsWhateverTheNames(t *testing.T) {
	tests := map[string]struct {
		names []string
		long  string
	}{
		"longer than the usual column": {[]string{"home", "1945-resource-log-analystic"}, "1945-resource-log-analystic  "},
		"too long":                     {[]string{"home", strings.Repeat("n", 50)}, strings.Repeat("n", 31) + "…  "},
		"wide characters":              {[]string{"home", "日本語"}, "日本語 "},
	}
	for name, tt := range tests {
		var all []session.Session
		for _, n := range tt.names {
			all = append(all, session.Session{Title: "Fix login", Cwd: "/" + string([]rune(n)[:3]), Pane: session.Pane{ID: "%1", Session: n}})
		}
		lines, _ := PickList(all, time.Now(), Style{})
		if !strings.Contains(strings.Join(lines, "\n"), "\t"+tt.long) {
			t.Errorf("%s: no row starts with %q: %q", name, tt.long, lines)
		}
		for _, column := range []string{icons().idle, "/", "Fix login"} {
			var starts []int
			for _, l := range lines[1:] {
				before, _, _ := strings.Cut(l, column)
				starts = append(starts, width(before))
			}
			if starts[0] != starts[1] {
				t.Errorf("%s: %q starts at columns %v: %q", name, column, starts, lines[1:])
			}
		}
	}
}

func TestPickListNameColumnFitsTheListedSessions(t *testing.T) {
	home := session.Session{Title: "Fix login", Pane: session.Pane{ID: "%1", Session: "home"}}
	hidden := session.Session{Pane: session.Pane{ID: "%2", Session: strings.Repeat("n", 30)}}
	wide := func(n int) session.Session {
		return session.Session{Title: "Fix login", Pane: session.Pane{ID: "%2", Session: strings.Repeat("語", n)}}
	}
	tests := map[string]struct {
		all  []session.Session
		want int
	}{
		"a hidden session does not widen it": {[]session.Session{home, hidden}, 20},
		"wide name within the usual column":  {[]session.Session{home, wide(8)}, 20},
		"wide name past the usual column":    {[]session.Session{home, wide(12)}, 24},
	}
	for name, tt := range tests {
		lines, _ := PickList(tt.all, time.Now(), Style{})
		for _, l := range lines[1:] {
			_, row, _ := strings.Cut(l, "\t")
			before, _, _ := strings.Cut(row, "  "+icons().idle)
			if got := width(before); got != tt.want {
				t.Errorf("%s: name column is %d wide, want %d: %q", name, got, tt.want, l)
			}
			if strings.Contains(before, "…") {
				t.Errorf("%s: name is cut although it fits: %q", name, l)
			}
		}
	}
}

func TestPickListKeepsTheEndOfALongPath(t *testing.T) {
	s := session.Session{Title: "T", Cwd: "/" + strings.Repeat("d", 60) + "/app", Pane: session.Pane{ID: "%1", Session: "home"}}
	lines, _ := PickList([]session.Session{s}, time.Now(), Style{})
	if want := "  …" + strings.Repeat("d", 35) + "/app  "; !strings.Contains(lines[1], want) {
		t.Errorf("row must hold the path as %q: %q", want, lines[1])
	}
}
