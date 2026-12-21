package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ccst/internal/seen"
	"ccst/internal/session"
)

func TestPickArgsLetTheQueryMoveTheCursor(t *testing.T) {
	args := pickArgs("/tmp/fzf.sock", flagAction("ccst", "/tmp/list"))

	for _, banned := range []string{"--no-sort", "--track"} {
		if slices.Contains(args, banned) {
			t.Errorf("pickArgs contains %s, which keeps the cursor off the best match", banned)
		}
	}
	i := slices.Index(args, "--bind")
	if i < 0 || i+1 >= len(args) {
		t.Fatalf("pickArgs has no --bind: %v", args)
	}
	for _, bind := range []string{"change:first", "load:untrack-current"} {
		if !strings.Contains(args[i+1], bind) {
			t.Errorf("--bind %q lacks %s", args[i+1], bind)
		}
	}
	if !slices.Contains(args, "--id-nth=1") {
		t.Errorf("pickArgs lacks --id-nth=1, needed to follow a pane across reloads")
	}
}

func TestRefreshActionTracksTheRowAcrossTheReload(t *testing.T) {
	got := refreshAction("/tmp/it's/list")
	want := "track-current+reload-sync(cat " + shellQuote("/tmp/it's/list") + ")+refresh-preview"
	if got != want {
		t.Errorf("refreshAction = %q, want %q", got, want)
	}
}

func TestFlagActionFlagsThenReloadsWithoutTracking(t *testing.T) {
	got := flagAction("/opt/my bin/ccst", "/tmp/list")
	want := "execute-silent('/opt/my bin/ccst' done {1})+reload-sync('/opt/my bin/ccst' pick-list || cat '/tmp/list')+refresh-preview"
	if got != want {
		t.Errorf("flagAction = %q, want %q", got, want)
	}
	if !slices.Contains(pickArgs("/tmp/fzf.sock", got), "ctrl-d:"+got) {
		t.Error("pickArgs does not bind ctrl-d to the flag action")
	}
}

func TestFlaggableTakesOnlyIdleSessionsInThePane(t *testing.T) {
	all := []session.Session{
		{ID: "idle", Pane: session.Pane{ID: "%1"}, State: session.Idle},
		{ID: "busy", Pane: session.Pane{ID: "%2"}, State: session.Running},
		{ID: "asks", Pane: session.Pane{ID: "%3"}, State: session.Waiting},
	}
	got, err := flaggable(all, "%1")
	if err != nil || len(got) != 1 || got[0].ID != "idle" {
		t.Errorf("flaggable(%%1) = %v, %v", got, err)
	}
	for _, pane := range []string{"%2", "%3", "%9"} {
		if got, err := flaggable(all, pane); err == nil {
			t.Errorf("flaggable(%s) = %v, want an error", pane, got)
		}
	}
}

func TestToggleDoneRoundTripsAndMovesAPaneTogether(t *testing.T) {
	now := time.UnixMilli(1_700_000_000_000)
	finished := now.Add(-time.Hour)
	store, _ := seen.Load(filepath.Join(t.TempDir(), "seen.json"))
	unread := func(id string) bool { return session.IsUnread(session.Idle, finished, store.SeenAt(id)) }

	for _, visible := range []bool{false, true} {
		pane := []session.Session{{ID: "a", Pane: session.Pane{Visible: visible}}, {ID: "b", Pane: session.Pane{Visible: visible}}}
		store.Mark("a", now)
		store.Mark("b", now)

		toggleDone(store, pane, now)
		if !unread("a") || !unread("b") {
			t.Fatalf("visible=%v: seen sessions must become done", visible)
		}

		pane[0].Unread = true
		toggleDone(store, pane, now)
		if unread("a") || unread("b") {
			t.Errorf("visible=%v: a pane with a done session must become seen as a whole", visible)
		}
	}
}
