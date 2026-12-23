package tmux

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func startServer(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not installed")
	}
	t.Setenv("TMUX_TMPDIR", t.TempDir())
	t.Setenv("TMUX", "")
	must(t, "-f", "/dev/null", "new-session", "-d", "-s", "panel", "-x", "200", "-y", "50", "sleep 1000")
	t.Cleanup(func() { exec.Command("tmux", "kill-server").Run() })
}

func must(t *testing.T, args ...string) string {
	t.Helper()
	out, err := run(args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func newHome(t *testing.T, name string) string {
	return must(t, "new-session", "-d", "-s", name, "-P", "-F", "#{pane_id}", "sleep 1000")
}

func sessionOf(t *testing.T, pane string) string {
	t.Helper()
	rows, err := query([]string{"list-panes", "-a"}, "#{pane_id}", "#{session_name}")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r[0] == pane {
			return r[1]
		}
	}
	return ""
}

func openTestPanel(t *testing.T) string {
	t.Helper()
	sidebar, err := OpenPanel("sleep 1000")
	if err != nil {
		t.Fatal(err)
	}
	if err := SetupPanel(sidebar); err != nil {
		t.Fatal(err)
	}
	return sidebar
}

func TestBorrowAndReturnKeepThePaneInPlace(t *testing.T) {
	startServer(t)
	pane := newHome(t, "work")
	must(t, "split-window", "-d", "-t", pane, "sleep 1000")
	before := must(t, "list-panes", "-t", "work", "-F", "#{pane_id} #{pane_width}x#{pane_height}")
	sidebar := openTestPanel(t)

	if err := Borrow(pane, "sleep 1000", Arrangement{Sidebar: sidebar}); err != nil {
		t.Fatal(err)
	}
	w, err := Panel(sidebar)
	if err != nil || len(w.Tiles) != 1 || w.Tiles[0] != (Tile{ID: pane, Borrowed: true}) {
		t.Fatalf("Panel = %+v, %v", w, err)
	}
	if got := Panes()[pane].Session; got != "work" {
		t.Errorf("borrowed pane is listed under %q, want work", got)
	}
	if err := Borrow(pane, "sleep 1000", Arrangement{Sidebar: sidebar}); err == nil {
		t.Error("a pane can be borrowed twice")
	}
	if err := Return(pane, Arrangement{}); err != nil {
		t.Fatal(err)
	}
	if after := must(t, "list-panes", "-t", "work", "-F", "#{pane_id} #{pane_width}x#{pane_height}"); after != before {
		t.Errorf("home window after return:\n%s\nwant:\n%s", after, before)
	}
	if err := Return(pane, Arrangement{}); err == nil {
		t.Error("a returned pane still counts as borrowed")
	}
}

func TestReturnAfterTheHomeWasClosed(t *testing.T) {
	startServer(t)
	sidebar := openTestPanel(t)

	window := newHome(t, "window")
	must(t, "new-window", "-d", "-t", "window:", "sleep 1000")
	whole := newHome(t, "whole")
	for _, p := range []string{window, whole} {
		if err := Borrow(p, "sleep 1000", Arrangement{Sidebar: sidebar}); err != nil {
			t.Fatal(err)
		}
	}
	must(t, "kill-pane", "-t", must(t, "display-message", "-p", "-t", window, "#{"+optSlot+"}"))
	must(t, "kill-session", "-t", "whole")

	if err := ReturnAll(); err != nil {
		t.Fatal(err)
	}
	for pane, want := range map[string]string{window: "window", whole: "whole"} {
		if got := sessionOf(t, pane); got != want {
			t.Errorf("pane went to session %q, want %q", got, want)
		}
	}
}

func TestBorrowManyKeepsOrderAndSidebarFirst(t *testing.T) {
	startServer(t)
	sidebar := openTestPanel(t)
	var want []string
	for _, name := range strings.Split("abcdefgh", "") {
		p := newHome(t, name)
		want = append(want, p)
		if err := Borrow(p, "sleep 1000", Arrangement{Sidebar: sidebar}); err != nil {
			t.Fatal(err)
		}
	}
	must(t, "swap-pane", "-d", "-s", sidebar, "-t", want[2])

	w, err := Panel(sidebar)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, tile := range w.Tiles {
		got = append(got, tile.ID)
	}
	if !slices.Equal(got, want) {
		t.Errorf("tiles = %v, want %v", got, want)
	}
	if first, _, _ := strings.Cut(must(t, "list-panes", "-t", sidebar, "-F", "#{pane_id}"), "\n"); first != sidebar {
		t.Errorf("first pane is %s, want the sidebar %s", first, sidebar)
	}
}

func TestHoldsSlot(t *testing.T) {
	startServer(t)
	sidebar := openTestPanel(t)
	pane := newHome(t, "work")
	if err := Borrow(pane, "sleep 1000", Arrangement{Sidebar: sidebar}); err != nil {
		t.Fatal(err)
	}
	slot := must(t, "display-message", "-p", "-t", pane, "#{"+optSlot+"}")
	if held, err := HoldsSlot(slot, pane); err != nil || !held {
		t.Error("the slot of a borrowed pane is in use")
	}
	if held, err := HoldsSlot("%999", pane); err != nil || held {
		t.Error("another pane does not hold the slot")
	}
	must(t, "kill-pane", "-t", pane)
	if held, err := HoldsSlot(slot, pane); err != nil || held {
		t.Error("the slot of a closed pane is free")
	}
}

func TestBorrowWithABadLayoutStillRecordsTheSlot(t *testing.T) {
	startServer(t)
	sidebar := openTestPanel(t)
	pane := newHome(t, "work")
	if err := Borrow(pane, "sleep 1000", Arrangement{Sidebar: sidebar, Layout: "garbage"}); err == nil {
		t.Error("a bad layout must be reported")
	}
	if w, err := Panel(sidebar); err != nil || len(w.Tiles) != 1 || !w.Tiles[0].Borrowed {
		t.Fatalf("Panel = %+v, %v, want the pane borrowed", w, err)
	}
	if err := Return(pane, Arrangement{}); err != nil {
		t.Fatal(err)
	}
	if got := sessionOf(t, pane); got != "work" {
		t.Errorf("pane went to %q, want work", got)
	}
}

func TestOpenPanelPassesTheEnvironment(t *testing.T) {
	startServer(t)
	out := filepath.Join(t.TempDir(), "env")
	if _, err := OpenPanel("echo $SLARM_TEST > "+out+"; sleep 1000", "SLARM_TEST=yes"); err != nil {
		t.Fatal(err)
	}
	var got []byte
	for range 100 {
		if got, _ = os.ReadFile(out); len(got) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if string(got) != "yes\n" {
		t.Errorf("the pane saw %q, want yes", got)
	}
}

func TestTilesAreLabelledWithTheirHome(t *testing.T) {
	startServer(t)
	sidebar := openTestPanel(t)
	for _, home := range []string{"0", "work"} {
		pane := newHome(t, home)
		if err := Borrow(pane, "sleep 1000", Arrangement{Sidebar: sidebar}); err != nil {
			t.Fatal(err)
		}
		if got := must(t, "display-message", "-p", "-t", pane, borderFormat); !strings.Contains(got, " "+home+" ") {
			t.Errorf("tile from %q is labelled %q", home, got)
		}
	}
}

func TestTilesShowTheirGivenTitle(t *testing.T) {
	startServer(t)
	sidebar := openTestPanel(t)
	pane := newHome(t, "work")
	must(t, "select-pane", "-t", pane, "-T", "hostname")
	if err := Borrow(pane, "sleep 1000", Arrangement{Sidebar: sidebar}); err != nil {
		t.Fatal(err)
	}
	border := func() string { return must(t, "display-message", "-p", "-t", pane, borderFormat) }
	// tmux turns "##" back into "#" only when it draws the border
	for title, want := range map[string]string{"Fix login": "Fix login", "0": "0", "a, b} c": "a, b} c", "wait;": "wait;", "#[fg=red]x": "##[fg=red]x", "": "hostname"} {
		if err := SetTitle(pane, title); err != nil {
			t.Fatal(err)
		}
		if got := border(); !strings.HasSuffix(strings.TrimRight(got, " "), "#[fg=white] "+want) {
			t.Errorf("title %q is shown as %q, want %q", title, got, want)
		}
	}
	if err := SetTitle(pane, "Fix login"); err != nil {
		t.Fatal(err)
	}
	if err := Return(pane, Arrangement{}); err != nil {
		t.Fatal(err)
	}
	if got := must(t, "show-options", "-p", "-t", pane); strings.Contains(got, "@slarm") {
		t.Errorf("options left on the returned pane: %s", got)
	}
}
