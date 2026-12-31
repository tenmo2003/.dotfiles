package view

import (
	"slices"
	"strings"
	"testing"
	"time"

	"slarm/internal/session"
)

func TestRecentRow(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	got := recentRows([]session.Session{
		{ID: "a", Title: "Fix login", LastPrompt: "ship\tit", Cwd: "/p", Since: now.Add(-time.Hour)},
		{ID: "b", LastPrompt: "go", Cwd: "/q", Since: now.Add(-100 * 24 * time.Hour)},
	}, now, Style{})
	pad := strings.Repeat(" ", 38)
	want := []string{"a\t1h    /p" + pad + "  Fix login  › ship it", "b\t100d  /q" + pad + "  › go"}
	if !slices.Equal(got, want) {
		t.Errorf("RecentRow =\n%q\nwant\n%q", got, want)
	}
}

func TestRecentRowKeepsTheEndOfALongPath(t *testing.T) {
	t.Setenv("HOME", "/home/me")
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	got := recentRows([]session.Session{
		{ID: "a", Title: "T", Cwd: "/home/me/" + strings.Repeat("d", 40) + "/app", Since: now},
		{ID: "b", Title: "T", Cwd: "/home/me/app", Since: now},
	}, now, Style{})
	want := []string{"a\t0s    …" + strings.Repeat("d", 35) + "/app  T", "b\t0s    ~/app" + strings.Repeat(" ", 35) + "  T"}
	if !slices.Equal(got, want) {
		t.Errorf("RecentRow =\n%q\nwant\n%q", got, want)
	}
}

func recentRows(closed []session.Session, now time.Time, st Style) []string {
	var rows []string
	for _, s := range closed {
		rows = append(rows, RecentRow(s, now, st))
	}
	return rows
}

func TestRecentRowAlignsTitlesAfterWidePaths(t *testing.T) {
	rows := recentRows([]session.Session{{ID: "a", Title: "T", Cwd: "/app"}, {ID: "b", Title: "T", Cwd: "/日本語"}}, time.Now(), Style{})
	for _, row := range rows {
		before, _, _ := strings.Cut(row, "T")
		if got, want := width(before), width("a\t")+4+2+40+2; got != want {
			t.Errorf("title starts at column %d, want %d: %q", got, want, row)
		}
	}
}
