package view

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"slarm/internal/session"
)

func TestListSeparatesCards(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	all := []session.Session{
		{Name: "api-1", Cwd: "/srv/api", State: session.Waiting, Since: now.Add(-3 * time.Minute),
			Title: "Fix login", LastPrompt: "and logout too",
			Pane: session.Pane{ID: "%1", Session: "api", WindowIdx: 2, PaneIdx: 1}},
		{Name: "api-2", Cwd: "/srv/api", State: session.Idle,
			Pane: session.Pane{ID: "%2", Session: "api", WindowIdx: 3, PaneIdx: 1}},
	}
	var buf bytes.Buffer
	List(&buf, session.GroupByTmux(all), all, now, Style{Width: 80})
	lines := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")

	want := []string{
		" 1 waiting  0 running  1 idle",
		"",
		"━━ api " + strings.Repeat("━", 80-width("━━ api ")-width(" 1 waiting · 1 idle")) + " 1 waiting · 1 idle",
		"",
		"  ┃ " + icons().waiting + " waiting  Fix login                                                2.1 · 3m",
		"  ┃            › and logout too",
		"  ┃            /srv/api  ·  api-1",
		"",
		"  ┃ " + icons().idle + " idle     (no title yet)                                                3.1",
		"  ┃            /srv/api  ·  api-2",
	}
	if len(lines) != len(want) {
		t.Fatalf("got %d lines, want %d:\n%s", len(lines), len(want), buf.String())
	}
	for _, i := range []int{2, 4, 8} {
		if n := width(lines[i]); n != 80 {
			t.Errorf("line %d is %d runes, want it to fill the 80-column width", i, n)
		}
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("line %d:\n got %q\nwant %q", i, lines[i], want[i])
		}
	}
}

func withPane(s session.Session, now time.Time) session.Session {
	s.Pane = session.Pane{ID: "%9", Session: "x", WindowIdx: 12, PaneIdx: 3}
	s.Since = now.Add(-30 * time.Hour)
	return s
}

func TestCardFitsWidth(t *testing.T) {
	wide := session.Session{Name: "名前", Cwd: "/tmp/プロジェクト",
		Title: strings.Repeat("日本語のタイトル🚀", 20), LastPrompt: strings.Repeat("Tiếng Việt 👍 ", 30), State: session.Waiting}
	s := session.Session{Name: strings.Repeat("n", 200), Cwd: "/" + strings.Repeat("d", 200),
		Title: strings.Repeat("t", 200), LastPrompt: strings.Repeat("p", 200), State: session.Running}
	now := time.Now()
	for _, s := range []session.Session{s, wide, withPane(s, now)} {
		for _, cols := range []int{40, 60, 100, 200} {
			for _, line := range card(s, now, cols, Style{}) {
				if n := width(line); n > cols {
					t.Errorf("width %d: line is %d columns: %q", cols, n, line)
				}
			}
		}
	}
}

func TestGroupHeaderFitsWidth(t *testing.T) {
	g := session.Group{Name: strings.Repeat("long-session-name-", 6), Sessions: []session.Session{{State: session.Idle}}}
	for _, cols := range []int{40, 80} {
		if n := width(groupHeader(g, cols, Style{})); n != cols {
			t.Errorf("width %d: header is %d columns", cols, n)
		}
	}
}

func TestWidthCountsCells(t *testing.T) {
	for s, want := range map[string]int{
		"abc":        3,
		"日本":         4,
		"🚀x":         3,
		"e\u0301":    1,
		"Tiếng Việt": 10,
	} {
		if got := width(s); got != want {
			t.Errorf("width(%q) = %d, want %d", s, got, want)
		}
	}
	if got := clip("日本語", 4); got != "日…" {
		t.Errorf("clip = %q", got)
	}
	if got := truncate("/a/日本", 4); got != "…本" {
		t.Errorf("truncate = %q", got)
	}
}
