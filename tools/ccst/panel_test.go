package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ccst/internal/panel"
	"ccst/internal/session"
	"ccst/internal/tmux"
	"ccst/internal/view"
)

// NOTE: a slot runs this executable with "panel-slot". Under go test that is the test binary,
// which would run the whole suite again inside every slot.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "panel-slot" {
		time.Sleep(20 * time.Second)
		return
	}
	os.Exit(m.Run())
}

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
		s.sessions = append(s.sessions, session.Session{ID: name, Title: name, Pane: session.Pane{ID: pane, Session: name}})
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

func TestBlankSessionsAreListedOnlyWhileShown(t *testing.T) {
	s := testSidebar(t, "200", "a", "blank")
	s.sessions[1].Title = ""
	s.sessions = append(s.sessions, session.Session{ID: "outside", Title: "outside"})
	listed := func() (ids []string) {
		for _, r := range s.rows {
			ids = append(ids, r.ID)
		}
		return ids
	}
	s.sync()
	if got := listed(); !slices.Equal(got, []string{"a"}) {
		t.Errorf("listed %v, want [a]", got)
	}
	s.show(s.sessions[1].Pane.ID)
	s.sync()
	if got := listed(); !slices.Equal(got, []string{"a", "blank"}) {
		t.Errorf("listed %v, want the shown blank session too", got)
	}
}

func TestShowAndHideAlreadyApplyTheFinalLayout(t *testing.T) {
	s := testSidebar(t, "200", "a", "b", "c")
	s.sync()
	geometry := func() string {
		return tmuxRun(t, "list-panes", "-t", s.pane, "-F", "#{pane_id} #{pane_left},#{pane_top} #{pane_width}x#{pane_height}")
	}
	check := func(action string) {
		t.Helper()
		planned, before := s.applied, geometry()
		s.applied = arrangement{}
		s.sync()
		if s.applied != planned || geometry() != before {
			t.Errorf("%s needed a second layout:\n%s\nthen:\n%s", action, before, geometry())
		}
		if active := tmuxRun(t, "display-message", "-p", "-t", s.window.ID, "#{pane_id}"); active != s.pane {
			t.Errorf("%s moved the focus to %s", action, active)
		}
	}
	for _, ss := range s.sessions {
		s.show(ss.Pane.ID)
		check("showing " + ss.ID)
	}
	s.hide(s.sessions[1].Pane.ID)
	check("hiding b")
}

func TestHidingATileWhoseHomeIsGoneStillArrangesTheRest(t *testing.T) {
	for _, gone := range []string{"window", "session"} {
		t.Run(gone, func(t *testing.T) {
			s := testSidebar(t, "200", "a", "b", "c")
			s.state.Layout = panel.Cols
			for _, ss := range s.sessions {
				s.show(ss.Pane.ID)
			}
			s.sync()
			if gone == "window" {
				tmuxRun(t, "new-window", "-d", "-t", "a:", "sleep 20")
				tmuxRun(t, "kill-window", "-t", "a:0")
			} else {
				tmuxRun(t, "kill-session", "-t", "a")
			}

			s.hide(s.sessions[0].Pane.ID)
			s.sync()
			if s.state.Sidebar != panel.DefaultSidebar {
				t.Errorf("sidebar width became %d", s.state.Sidebar)
			}
			if got := tmuxRun(t, "list-panes", "-t", s.pane, "-F", "#{pane_width}"); got != "38\n80\n80" {
				t.Errorf("pane widths = %q, want 38, 80 and 80", got)
			}
		})
	}
}

func TestTheCursorFollowsItsSessionWhenRowsReorder(t *testing.T) {
	s := testSidebar(t, "200", "a", "b", "c")
	s.sync()
	s.cursor = 0
	followed := s.rows[0].ID
	for i := range s.sessions {
		if s.sessions[i].ID != followed {
			s.sessions[i].Unread = true
		}
	}
	s.sync()
	if s.cursor != 2 || s.rows[s.cursor].ID != followed {
		t.Errorf("cursor is on row %d (%s), want %s on row 2", s.cursor, s.rows[s.cursor].ID, followed)
	}
}

func TestANarrowWindowKeepsTheSavedWidth(t *testing.T) {
	s := testSidebar(t, "60", "a")
	s.show(s.sessions[0].Pane.ID)
	s.sync()
	s.sync()
	if s.window.Sidebar != 30 || s.state.Sidebar != panel.DefaultSidebar {
		t.Errorf("sidebar is %d wide and saved as %d, want 30 and %d", s.window.Sidebar, s.state.Sidebar, panel.DefaultSidebar)
	}
}

func TestSidebarEnvForwardsWhatIconsDependOn(t *testing.T) {
	t.Setenv("CCST_ICONS", "")
	t.Setenv("SSH_CONNECTION", "")
	if got := sidebarEnv(); len(got) != 0 {
		t.Errorf("sidebarEnv = %v, want nothing", got)
	}
	t.Setenv("CCST_ICONS", "plain")
	t.Setenv("SSH_CONNECTION", "1 2 3 4")
	if got := sidebarEnv(); !slices.Equal(got, []string{"CCST_ICONS=plain", "SSH_CONNECTION=1 2 3 4"}) {
		t.Errorf("sidebarEnv = %q", got)
	}
}

func TestEveryLayoutTabFitsTheNarrowestSidebar(t *testing.T) {
	narrowest := panel.ClampSidebar(0, 200)
	for _, current := range layoutNames() {
		var list view.Sidebar
		lines, _ := list.Render(view.SidebarContent{Layouts: layoutNames(), Layout: current, Height: 20}, time.Now(), view.Style{Width: narrowest})
		if !strings.Contains(strings.Join(lines, "\n"), "["+current+"]") {
			t.Errorf("%s is cut off in a sidebar %d wide", current, narrowest)
		}
	}
}

func TestTileTitlesMatchTheSidebar(t *testing.T) {
	s := testSidebar(t, "200", "a", "b")
	a := s.sessions[0].Pane.ID
	title := func() string { return tmuxRun(t, "display-message", "-p", "-t", a, "#{@ccst_title}") }
	s.sync()
	s.show(a)
	if got := title(); got != "a" {
		t.Errorf("title right after showing = %q, want a", got)
	}
	s.sessions[0].Title = "renamed"
	s.sync()
	if got := title(); got != "renamed" {
		t.Errorf("title after a rename = %q, want renamed", got)
	}
	s.hide(a)
	s.sync()
	s.show(a)
	s.sync()
	if got := title(); got != "renamed" {
		t.Errorf("title after showing again = %q, want renamed", got)
	}
	s.sessions = s.sessions[1:]
	s.sync()
	if got := title(); got != "" {
		t.Errorf("title once Claude is gone = %q, want none", got)
	}
}

func TestATileIsNamedAfterTheLatestSessionInItsPane(t *testing.T) {
	now := time.Now()
	older := session.Session{Title: "older", Since: now.Add(-time.Hour), Pane: session.Pane{ID: "%1"}}
	newer := session.Session{Title: "newer", Since: now, Pane: session.Pane{ID: "%1"}}
	for _, all := range [][]session.Session{{older, newer}, {newer, older}} {
		if got := (&sidebar{sessions: all}).titleOf("%1"); got != "newer" {
			t.Errorf("titleOf = %q, want newer", got)
		}
	}
}

func TestAPaneMovedInByHandGetsItsTitleAgain(t *testing.T) {
	s := testSidebar(t, "200", "a")
	a := s.sessions[0].Pane.ID
	s.sync()
	s.show(a)
	s.sync()
	s.hide(a)
	s.sync()
	tmuxRun(t, "join-pane", "-d", "-h", "-s", a, "-t", s.pane)
	s.sync()
	if got := tmuxRun(t, "display-message", "-p", "-t", a, "#{@ccst_title}"); got != "a" {
		t.Errorf("title = %q, want a", got)
	}
}

func TestEveryTileFollowsItsSessionsTitle(t *testing.T) {
	s := testSidebar(t, "200", "a", "b")
	s.sync()
	for _, ss := range s.sessions {
		s.show(ss.Pane.ID)
	}
	s.sync()
	for i := range s.sessions {
		s.sessions[i].Title, s.sessions[i].LastPrompt = "", "prompt of "+s.sessions[i].ID
	}
	s.sync()
	for _, ss := range s.sessions {
		if got := tmuxRun(t, "display-message", "-p", "-t", ss.Pane.ID, "#{@ccst_title}"); got != ss.LastPrompt {
			t.Errorf("tile %s is titled %q, want %q", ss.ID, got, ss.LastPrompt)
		}
	}
}

func TestATitleThatCannotBeSetIsReportedAndRetried(t *testing.T) {
	s := testSidebar(t, "100")
	s.setTitle("%999")
	if _, cached := s.titles["%999"]; cached || s.message == "" {
		t.Errorf("cached = %v, message = %q, want an error and no cached title", cached, s.message)
	}
}
