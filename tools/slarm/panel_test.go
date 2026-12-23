package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"slarm/internal/panel"
	"slarm/internal/session"
	"slarm/internal/term"
	"slarm/internal/tmux"
	"slarm/internal/view"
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
	t.Setenv("SLARM_ICONS", "")
	t.Setenv("SSH_CONNECTION", "")
	if got := sidebarEnv(); len(got) != 0 {
		t.Errorf("sidebarEnv = %v, want nothing", got)
	}
	t.Setenv("SLARM_ICONS", "plain")
	t.Setenv("SSH_CONNECTION", "1 2 3 4")
	if got := sidebarEnv(); !slices.Equal(got, []string{"SLARM_ICONS=plain", "SSH_CONNECTION=1 2 3 4"}) {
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
	title := func() string { return tmuxRun(t, "display-message", "-p", "-t", a, "#{@slarm_title}") }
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
	if got := tmuxRun(t, "display-message", "-p", "-t", a, "#{@slarm_title}"); got != "a" {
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
		if got := tmuxRun(t, "display-message", "-p", "-t", ss.Pane.ID, "#{@slarm_title}"); got != ss.LastPrompt {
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

func press(s *sidebar, keys string) {
	for _, e := range term.Events([]byte(keys)) {
		s.handle(e)
		s.sync()
	}
}

func rowTitles(s *sidebar) string {
	var titles []string
	for _, r := range s.rows {
		titles = append(titles, r.Title)
	}
	return strings.Join(titles, " ")
}

func TestNextAttentionWrapsAndSkipsTheRest(t *testing.T) {
	s := &sidebar{rows: []session.Session{{State: session.Waiting}, {State: session.Running}, {Unread: true}, {}}}
	for _, step := range []struct {
		key  byte
		want int
	}{{'n', 2}, {'n', 0}, {'N', 2}, {'N', 0}} {
		s.handle(term.Event{Char: step.key})
		if s.cursor != step.want {
			t.Fatalf("%c moved to %d, want %d", step.key, s.cursor, step.want)
		}
	}
	for _, rows := range [][]session.Session{nil, {{State: session.Running}}} {
		s = &sidebar{rows: rows}
		s.handle(term.Event{Char: 'n'})
		if s.cursor != 0 || s.message == "" {
			t.Errorf("with nothing to go to: cursor %d, message %q", s.cursor, s.message)
		}
	}
}

func TestFilterTypingAndClearing(t *testing.T) {
	s := testSidebar(t, "200", "alpha", "beta", "quota")
	s.sync()
	all := rowTitles(s)
	press(s, "/q")
	if got := rowTitles(s); got != "quota" || !s.typing {
		t.Fatalf("after /q rows = %q, typing = %v", got, s.typing)
	}
	press(s, "é")
	if s.filter != "qé" || len(s.rows) != 0 {
		t.Fatalf("filter = %q with rows %q", s.filter, rowTitles(s))
	}
	press(s, "\x7f\r")
	if s.filter != "q" || s.typing || rowTitles(s) != "quota" {
		t.Fatalf("after backspace and enter: filter %q, typing %v, rows %q", s.filter, s.typing, rowTitles(s))
	}
	press(s, "\x1b")
	if s.filter != "" || rowTitles(s) != all || s.rows[s.cursor].Title != "quota" {
		t.Errorf("after esc: filter %q, rows %q, cursor %d", s.filter, rowTitles(s), s.cursor)
	}
	press(s, "/\x7f")
	if s.typing {
		t.Error("backspace on an empty filter should leave it")
	}
}

func TestHelpSwallowsTheKeyThatClosesIt(t *testing.T) {
	s := &sidebar{}
	s.handle(term.Event{Char: '?'})
	if !s.help {
		t.Fatal("? did not open the help")
	}
	if quit := s.handle(term.Event{Char: 'q'}); quit || s.help {
		t.Errorf("q in the help: quit = %v, help = %v", quit, s.help)
	}
}

func TestOnlyPutsTheOtherTilesAway(t *testing.T) {
	s := testSidebar(t, "200", "a", "b", "c")
	s.sync()
	s.show(s.sessions[0].Pane.ID)
	s.sync()
	s.show(s.sessions[1].Pane.ID)
	s.sync()
	for _, keep := range []int{1, 2} {
		pane := s.sessions[keep].Pane.ID
		s.cursor = slices.IndexFunc(s.rows, func(r session.Session) bool { return r.Pane.ID == pane })
		s.unshown = []string{"remembered"}
		press(s, "o")
		if got := tileIDs(s.window); !slices.Equal(got, []string{pane}) {
			t.Errorf("tiles = %v, want only %s", got, pane)
		}
		if !slices.Equal(s.state.Selected, []string{s.sessions[keep].ID}) {
			t.Errorf("remembered selection = %v", s.state.Selected)
		}
	}
}

func TestGoHomeFollowsTheSessionToItsWindow(t *testing.T) {
	s := testSidebar(t, "200", "shown", "unshown")
	s.sync()
	// a client is needed to switch, so another tmux server attaches to this one
	tmuxRun(t, "-L", "outer", "-f", "/dev/null", "new-session", "-d", "-x", "200", "-y", "50",
		"env -u TMUX tmux -L default attach -t "+s.pane)
	client := func() string { return tmuxRun(t, "list-clients", "-F", "#{session_name}") }
	for deadline := time.Now().Add(5 * time.Second); client() == ""; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no client attached")
		}
	}
	panelSession := client()
	s.show(s.sessions[0].Pane.ID)
	s.sync()

	for _, ss := range s.sessions {
		tmuxRun(t, "switch-client", "-t", s.pane)
		s.cursor = slices.IndexFunc(s.rows, func(r session.Session) bool { return r.ID == ss.ID })
		press(s, "z")
		if s.message != "" || client() != ss.ID || client() == panelSession {
			t.Errorf("%s: the client is in %q, message %q", ss.ID, client(), s.message)
		}
		if active := tmuxRun(t, "display-message", "-p", "-t", "="+ss.ID+":", "#{pane_id}"); active != ss.Pane.ID {
			t.Errorf("%s: active pane is %s, want %s", ss.ID, active, ss.Pane.ID)
		}
		if len(s.window.Tiles) != 0 {
			t.Errorf("%s: tiles left in the panel: %v", ss.ID, s.window.Tiles)
		}
	}
}

func TestGoHomeKeepsAPaneThatLivesInThePanel(t *testing.T) {
	s := testSidebar(t, "200")
	pane := tmuxRun(t, "split-window", "-d", "-h", "-t", s.pane, "-P", "-F", "#{pane_id}", "sleep 20")
	s.sync()
	press(s, "z")
	if got := tileIDs(s.window); s.message != noOtherWindow || !slices.Equal(got, []string{pane}) {
		t.Errorf("message %q, tiles %v", s.message, got)
	}
}

func TestOnlyMakesRoomWhenTheTileDoesNotFit(t *testing.T) {
	s := testSidebar(t, "90", "a", "b", "c")
	s.state.Layout = panel.Cols
	s.sync()
	for _, ss := range s.sessions[:2] {
		s.show(ss.Pane.ID)
		s.sync()
	}
	c := s.sessions[2].Pane.ID
	if len(s.window.Tiles) != 2 {
		t.Fatalf("tiles = %v, want 2", s.window.Tiles)
	}
	if _, _, fits := s.plan(s.window, append(tileIDs(s.window), c)); fits {
		t.Fatal("the third tile fits, so this tests nothing")
	}
	s.cursor = slices.IndexFunc(s.rows, func(r session.Session) bool { return r.Pane.ID == c })
	press(s, "o")
	if got := tileIDs(s.window); !slices.Equal(got, []string{c}) || s.message != "" {
		t.Errorf("tiles = %v, message = %q, want only %s", got, s.message, c)
	}
}

func TestALayoutChosenFromOutsideWorksInEveryMode(t *testing.T) {
	for name, keys := range map[string]string{"list": "", "typing a filter": "/a", "help": "?"} {
		s := testSidebar(t, "200", "a")
		s.state.Layout = panel.Grid
		s.sync()
		press(s, keys)
		press(s, layoutKeys(panel.Rows))
		if s.state.Layout != panel.Rows || s.typing || s.help {
			t.Errorf("%s: layout = %s, typing = %v, help = %v", name, s.state.Layout, s.typing, s.help)
		}
	}
}

func TestOnlyChangesNothingWhenTheTileCannotFit(t *testing.T) {
	s := testSidebar(t, "60", "a", "c")
	s.state.Layout = panel.Rows
	tmuxRun(t, "split-window", "-d", "-h", "-t", s.pane, "sleep 20")
	s.sync()
	s.show(s.sessions[0].Pane.ID)
	s.sync()
	press(s, "2")
	before := tileIDs(s.window)
	s.cursor = slices.IndexFunc(s.rows, func(r session.Session) bool { return r.ID == "c" })
	press(s, "o")
	if got := tileIDs(s.window); len(before) != 2 || !slices.Equal(got, before) || s.message != noRoom {
		t.Errorf("tiles = %v, want %v untouched; message %q", got, before, s.message)
	}
	if !slices.Equal(s.state.Selected, []string{"a"}) {
		t.Errorf("remembered selection = %v, want a", s.state.Selected)
	}
}

func TestOnlyLeavesNoWarningOnceTheTileFits(t *testing.T) {
	s := testSidebar(t, "60", "a", "b", "c")
	s.state.Layout = panel.Rows
	s.sync()
	for _, ss := range s.sessions {
		s.show(ss.Pane.ID)
		s.sync()
	}
	press(s, "2")
	s.cursor = slices.IndexFunc(s.rows, func(r session.Session) bool { return r.ID == "a" })
	press(s, "o")
	if got := tileIDs(s.window); !slices.Equal(got, []string{s.sessions[0].Pane.ID}) || s.message != "" {
		t.Errorf("tiles = %v, message = %q", got, s.message)
	}
}

func pointAt(s *sidebar, id string) {
	s.cursor = slices.IndexFunc(s.rows, func(r session.Session) bool { return r.ID == id })
}

func TestAccentedLettersKeepTheCursorWhileFiltering(t *testing.T) {
	s := testSidebar(t, "200", "a", "b", "c")
	for i, title := range []string{"tiệm một", "tiệm hai", "tiem"} {
		s.sessions[i].Title = title
	}
	s.sync()
	last := s.rows[len(s.rows)-1]
	for _, r := range s.rows {
		if r.Title != "tiem" {
			last = r
		}
	}
	pointAt(s, last.ID)
	press(s, "/tiệm")
	if len(s.rows) != 2 || s.rows[s.cursor].ID != last.ID {
		t.Errorf("rows %q, cursor on %q, want it to stay on %q", rowTitles(s), s.rows[s.cursor].Title, last.Title)
	}
}

func TestEditingKeysInTheFilter(t *testing.T) {
	for _, tt := range []struct {
		keys, filter string
		typing       bool
	}{
		{"/a b", "a b", true},
		{"/ab\t", "ab", true},
		{"/ab\x08", "a", true},
		{"/ab\x15c", "c", true},
		{"/ab\x03", "", false},
		{"/ab\r/", "", true},
		{"/q\r", "q", false},
	} {
		s := testSidebar(t, "200", "a")
		s.sync()
		for _, e := range term.Events([]byte(tt.keys)) {
			if s.handle(e) {
				t.Errorf("%q quit the panel", tt.keys)
			}
			s.sync()
		}
		if s.filter != tt.filter || s.typing != tt.typing || len(s.listed) != 1 {
			t.Errorf("%q: filter %q, typing %v, %d listed", tt.keys, s.filter, s.typing, len(s.listed))
		}
	}
}

func TestArrowsMoveWhileTyping(t *testing.T) {
	s := testSidebar(t, "200", "xa", "xb")
	s.sync()
	press(s, "/x\x1b[B")
	if s.cursor != 1 || !s.typing {
		t.Errorf("cursor = %d, typing = %v", s.cursor, s.typing)
	}
}

func TestTheMouseInTheHelpTouchesNoSession(t *testing.T) {
	s := &sidebar{help: true, owner: []int{0}, rows: []session.Session{{}}}
	s.handle(term.Event{Key: term.WheelDown})
	if !s.help {
		t.Error("the wheel closed the help")
	}
	s.handle(term.Event{Key: term.Click, Row: 1})
	if s.help || s.message != "" {
		t.Errorf("after a click: help = %v, message = %q", s.help, s.message)
	}
}

func TestNextAttentionStaysOnTheOnlyOne(t *testing.T) {
	s := &sidebar{rows: []session.Session{{}, {State: session.Waiting}}, cursor: 1}
	s.handle(term.Event{Char: 'n'})
	if s.cursor != 1 || s.message != "" {
		t.Errorf("cursor = %d, message = %q", s.cursor, s.message)
	}
}

func TestOnlyWithManyTilesInEveryLayout(t *testing.T) {
	for _, layout := range panel.Layouts {
		s := testSidebar(t, "200", "a", "b", "c", "d")
		s.state.Layout = layout
		s.sync()
		for _, ss := range s.sessions[:3] {
			s.show(ss.Pane.ID)
			s.sync()
		}
		pointAt(s, "d")
		press(s, "o")
		if got := tileIDs(s.window); !slices.Equal(got, []string{s.sessions[3].Pane.ID}) || s.message != "" {
			t.Errorf("%s: tiles = %v, message = %q", layout, got, s.message)
		}
	}
}

func TestOnlyKeepsAPaneThatLivesInThePanel(t *testing.T) {
	s := testSidebar(t, "200", "a", "b")
	own := tmuxRun(t, "split-window", "-d", "-h", "-t", s.pane, "-P", "-F", "#{pane_id}", "sleep 20")
	s.sync()
	s.show(s.sessions[0].Pane.ID)
	s.sync()
	pointAt(s, "b")
	press(s, "o")
	got := tileIDs(s.window)
	if len(got) != 2 || !slices.Contains(got, own) || !slices.Contains(got, s.sessions[1].Pane.ID) || s.message == "" {
		t.Errorf("tiles = %v, message = %q, want %s and b", got, s.message, own)
	}
}

func TestFailuresAreShown(t *testing.T) {
	s := testSidebar(t, "200", "a", "b")
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	s.sync()
	press(s, "d")
	if s.message == "" {
		t.Error("d on a pane without a live session gave no message")
	}
	press(s, "z")
	if !strings.Contains(s.message, "client") {
		t.Errorf("z without a client gave %q, want tmux's own error", s.message)
	}
	s.show(s.sessions[0].Pane.ID)
	s.sync()
	before := tileIDs(s.window)
	s.rows = append(s.rows, session.Session{ID: "gone", Pane: session.Pane{ID: "%999"}})
	pointAt(s, "gone")
	press(s, "o")
	if got := tileIDs(s.window); !slices.Equal(got, before) || s.message == "" {
		t.Errorf("o on a pane that is gone: tiles %v, want %v; message %q", got, before, s.message)
	}
}

func TestOnlyAlreadyAppliesTheFinalLayout(t *testing.T) {
	for _, target := range []string{"b", "d"} {
		s := testSidebar(t, "200", "a", "b", "c", "d")
		s.sync()
		for _, ss := range s.sessions[:3] {
			s.show(ss.Pane.ID)
			s.sync()
		}
		slotOfC := tmuxRun(t, "display-message", "-p", "-t", s.sessions[2].Pane.ID, "#{@slarm_slot}")
		tmuxRun(t, "kill-pane", "-t", slotOfC)
		geometry := func() string {
			return tmuxRun(t, "list-panes", "-t", s.pane, "-F", "#{pane_id} #{pane_left},#{pane_top} #{pane_width}x#{pane_height}")
		}
		pointAt(s, target)
		s.handle(term.Event{Char: 'o'})
		planned, before := s.applied, geometry()
		s.applied = arrangement{}
		s.sync()
		if s.applied != planned || geometry() != before || s.message != "" {
			t.Errorf("o on %s needed a second layout (message %q):\n%s\nthen:\n%s", target, s.message, before, geometry())
		}
		if active := tmuxRun(t, "display-message", "-p", "-t", s.window.ID, "#{pane_id}"); active != s.pane {
			t.Errorf("o on %s moved the focus to %s", target, active)
		}
		for _, ss := range s.sessions {
			got := tmuxRun(t, "display-message", "-p", "-t", ss.Pane.ID, "#{session_name} #{@slarm_slot}#{@slarm_home}#{@slarm_title}")
			if ss.ID != target && got != ss.ID {
				t.Errorf("after o on %s, %s is at %q", target, ss.ID, got)
			}
		}
		if panes := strings.Fields(tmuxRun(t, "list-panes", "-a", "-F", "#{pane_id}")); len(panes) != 6 {
			t.Errorf("o on %s left %d panes, want 6: the sidebar, 4 sessions and 1 slot", target, len(panes))
		}
	}
}

func TestOnlyPutsTheSessionBeforeAPaneOfThePanel(t *testing.T) {
	for _, tiles := range []int{0, 1} {
		s := testSidebar(t, "200", "a", "b")
		own := tmuxRun(t, "split-window", "-d", "-h", "-t", s.pane, "-P", "-F", "#{pane_id}", "sleep 20")
		s.sync()
		for _, ss := range s.sessions[:tiles] {
			s.show(ss.Pane.ID)
			s.sync()
		}
		tmuxRun(t, "resize-pane", "-t", s.pane, "-x", "2")
		pointAt(s, "b")
		s.handle(term.Event{Char: 'o'})
		planned := s.applied
		s.sync()
		if got, want := tileIDs(s.window), []string{s.sessions[1].Pane.ID, own}; !slices.Equal(got, want) {
			t.Errorf("with %d tiles: got %v, want %v (message %q)", tiles, got, want, s.message)
		}
		if s.applied != planned {
			t.Errorf("with %d tiles: arranged twice, %v then %v", tiles, planned, s.applied)
		}
	}
}

func TestOnlyIgnoresATileThatJustClosed(t *testing.T) {
	for _, target := range []string{"a", "d"} {
		s := testSidebar(t, "200", "a", "b", "c", "d")
		s.sync()
		for _, ss := range s.sessions[:3] {
			s.show(ss.Pane.ID)
			s.sync()
		}
		tmuxRun(t, "kill-pane", "-t", s.sessions[1].Pane.ID)
		pointAt(s, target)
		press(s, "o")
		want := s.rows[s.cursor].Pane.ID
		if got := tileIDs(s.window); !slices.Equal(got, []string{want}) || s.message != "" {
			t.Errorf("o on %s: tiles = %v, want %s; message %q", target, got, want, s.message)
		}
	}
}

func showTiles(s *sidebar, ids ...string) {
	s.sync()
	for _, id := range ids {
		pointAt(s, id)
		s.show(s.rows[s.cursor].Pane.ID)
		s.sync()
	}
}

func pressOnly(s *sidebar, id string) {
	pointAt(s, id)
	s.handle(term.Event{Char: 'o'})
}

func TestOnlyMovesPanesInOneTmuxCommand(t *testing.T) {
	path, realTmux := os.Getenv("PATH"), ""
	for _, target := range []string{"b", "d"} {
		s := testSidebar(t, "200", "a", "b", "c", "d")
		showTiles(s, "a", "b", "c")
		if realTmux == "" {
			realTmux, _ = exec.LookPath("tmux")
		}
		dir := t.TempDir()
		log := filepath.Join(dir, "log")
		script := fmt.Sprintf("#!/bin/sh\necho \"$*\" >> '%s'\nexec '%s' \"$@\"\n", log, realTmux)
		if err := os.WriteFile(filepath.Join(dir, "tmux"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", dir+":"+path)
		pressOnly(s, target)
		t.Setenv("PATH", path)
		commands, _ := os.ReadFile(log)
		moves := 0
		for _, line := range strings.Split(string(commands), "\n") {
			for _, move := range []string{"swap-pane", "split-window", "kill-pane", "select-layout"} {
				if strings.Contains(line, move) {
					moves++
					break
				}
			}
		}
		if moves != 1 {
			t.Errorf("o on %s redraws the panel %d times:\n%s", target, moves, commands)
		}
	}
}

func TestOnlyNextToAPaneOfThePanelNeedsOneLayout(t *testing.T) {
	for _, layout := range panel.Layouts {
		for _, slotsGone := range []bool{false, true} {
			s := testSidebar(t, "200", "a", "b", "c")
			s.state.Layout = layout
			tmuxRun(t, "split-window", "-d", "-h", "-t", s.pane, "sleep 20")
			showTiles(s, "a", "b", "c")
			for _, i := range []int{0, 2} {
				if slotsGone {
					tmuxRun(t, "kill-pane", "-t", tmuxRun(t, "display-message", "-p", "-t", s.sessions[i].Pane.ID, "#{@slarm_slot}"))
				}
			}
			geometry := func() string { return tmuxRun(t, "display-message", "-p", "-t", s.pane, "#{window_layout}") }
			pressOnly(s, "b")
			planned, before := s.applied, geometry()
			s.applied = arrangement{}
			s.sync()
			if s.applied != planned || geometry() != before {
				t.Errorf("%s, slots gone %v: laid out again", layout, slotsGone)
			}
		}
	}
}

func TestOnlyLeavesTheHomeWindowAsItWas(t *testing.T) {
	s := testSidebar(t, "200", "a", "b", "d")
	a, b := s.sessions[0].Pane.ID, s.sessions[1].Pane.ID
	tmuxRun(t, "join-pane", "-d", "-s", b, "-t", a)
	state := func(pane string) string {
		return tmuxRun(t, "display-message", "-p", "-t", pane, "zoomed #{window_zoomed_flag} active #{pane_active}")
	}
	tmuxRun(t, "resize-pane", "-Z", "-t", a)
	showTiles(s, "a")
	pressOnly(s, "d")
	if got := state(a); got != "zoomed 1 active 1" {
		t.Errorf("a zoomed pane came home as %q", got)
	}
	tmuxRun(t, "resize-pane", "-Z", "-t", a)
	showTiles(s, "a")
	tmuxRun(t, "select-pane", "-t", b)
	pressOnly(s, "d")
	if got := state(b); got != "zoomed 0 active 1" {
		t.Errorf("the pane in use at home became %q", got)
	}
}

func TestAFailedOnlyKeepsWhatWasRemembered(t *testing.T) {
	s := testSidebar(t, "200", "a", "b")
	showTiles(s, "a")
	s.unshown = []string{"later"}
	tmuxRun(t, "kill-pane", "-t", s.sessions[1].Pane.ID)
	pressOnly(s, "b")
	if s.message == "" || !slices.Equal(s.unshown, []string{"later"}) {
		t.Errorf("message = %q, unshown = %v", s.message, s.unshown)
	}
}

func TestOnlySeesAPaneOpenedSinceTheLastRefresh(t *testing.T) {
	for _, target := range []string{"a", "b"} {
		s := testSidebar(t, "200", "a", "b")
		showTiles(s, "a")
		tmuxRun(t, "split-window", "-d", "-h", "-t", s.pane, "sleep 20")
		pressOnly(s, target)
		if s.message != "a pane opened in this panel stays" {
			t.Errorf("o on %s: message = %q", target, s.message)
		}
	}
}

func TestOnlyTitlesTheTileRightAway(t *testing.T) {
	s := testSidebar(t, "200", "a", "b")
	showTiles(s, "a")
	pressOnly(s, "b")
	if got := tmuxRun(t, "display-message", "-p", "-t", s.sessions[1].Pane.ID, "#{@slarm_title}"); got != "b" {
		t.Errorf("title = %q, want b", got)
	}
}
