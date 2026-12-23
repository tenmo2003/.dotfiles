package main

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ccst/internal/panel"
	"ccst/internal/session"
	"ccst/internal/tmux"
)

func TestSelectionFollowsTileOrder(t *testing.T) {
	all := []session.Session{
		{ID: "a", Pane: session.Pane{ID: "%1"}},
		{ID: "b", Pane: session.Pane{ID: "%2"}},
		{ID: "native", Pane: session.Pane{ID: "%3"}},
		{ID: "outside"},
	}
	tiles := []tmux.Tile{{ID: "%2", Borrowed: true}, {ID: "%3"}, {ID: "%9", Borrowed: true}, {ID: "%1", Borrowed: true}}
	if got := selection(all, tiles); !slices.Equal(got, []string{"b", "a"}) {
		t.Errorf("selection = %v, want [b a]", got)
	}
}

func TestWithBareTilesListsTilesWithoutClaude(t *testing.T) {
	all := []session.Session{{ID: "a", Pane: session.Pane{ID: "%1"}}}
	panes := func() map[string]session.Pane {
		return map[string]session.Pane{"%1": {ID: "%1"}, "%2": {ID: "%2", Session: "work"}}
	}
	got := withBareTiles(all, []tmux.Tile{{ID: "%1"}, {ID: "%2"}, {ID: "%3"}}, panes)
	if len(got) != 2 || got[1].Pane.Session != "work" {
		t.Errorf("withBareTiles = %+v, want the shell in %%2 added once", got)
	}
}

func TestLayoutKeysMatchTheSidebar(t *testing.T) {
	for i, l := range panel.Layouts {
		if got := layoutKey(l); got != string(rune('1'+i)) {
			t.Errorf("layoutKey(%s) = %s", l, got)
		}
	}
}

func tmuxRun(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("tmux", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("tmux %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// testSidebar runs on its own tmux server, which exits by itself once the sleeps end.
func testSidebar(t *testing.T, cols string, names ...string) *sidebar {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not installed")
	}
	t.Setenv("TMUX_TMPDIR", t.TempDir())
	t.Setenv("TMUX", "")
	s := &sidebar{statePath: filepath.Join(t.TempDir(), "panel.json")}
	s.state = panel.LoadState(s.statePath)
	s.pane = tmuxRun(t, "-f", "/dev/null", "new-session", "-d", "-x", cols, "-y", "50", "-P", "-F", "#{pane_id}", "sleep 20")
	for _, name := range names {
		pane := tmuxRun(t, "new-session", "-d", "-s", name, "-P", "-F", "#{pane_id}", "sleep 20")
		s.sessions = append(s.sessions, session.Session{ID: name, Pane: session.Pane{ID: pane, Session: name}})
	}
	return s
}

func TestSessionsWithoutRoomStayRemembered(t *testing.T) {
	s := testSidebar(t, "80", "a", "b", "c")
	s.state.Layout = panel.Cols
	s.state.Selected = []string{"a", "b", "c", "dead"}
	s.showSelected()
	s.sync()

	if len(s.window.Tiles) != 2 {
		t.Fatalf("%d tiles fit, want 2", len(s.window.Tiles))
	}
	if got := panel.LoadState(s.statePath).Selected; !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("remembered %v, want [a b c]", got)
	}

	s.state.Layout = panel.Rows
	for range 2 {
		s.cursor = slices.IndexFunc(s.rows, func(r session.Session) bool { return r.ID == "c" })
		s.toggle()
		s.sync()
	}
	if got := panel.LoadState(s.statePath).Selected; !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("after showing and hiding c: %v, want [a b]", got)
	}
}

func TestOnlyAManualResizeChangesTheSavedWidth(t *testing.T) {
	s := testSidebar(t, "200", "a", "b")
	s.state.Selected = []string{"a", "b"}
	s.showSelected()
	s.sync()

	tmuxRun(t, "resize-pane", "-Z", "-t", s.pane)
	s.sync()
	if s.state.Sidebar != panel.DefaultSidebar {
		t.Errorf("zooming the sidebar set its width to %d", s.state.Sidebar)
	}
	tmuxRun(t, "resize-pane", "-Z", "-t", s.pane)
	tmuxRun(t, "resize-window", "-t", s.pane, "-x", "100", "-y", "50")
	s.sync()
	if s.state.Sidebar != panel.DefaultSidebar {
		t.Errorf("resizing the window set the width to %d", s.state.Sidebar)
	}
	tmuxRun(t, "resize-pane", "-t", s.pane, "-x", "45")
	s.sync()
	if got := panel.LoadState(s.statePath).Sidebar; got != 45 {
		t.Errorf("saved width = %d after dragging to 45", got)
	}
}
