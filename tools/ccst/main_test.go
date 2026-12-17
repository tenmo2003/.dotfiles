package main

import (
	"slices"
	"strings"
	"testing"
)

func TestPickArgsLetTheQueryMoveTheCursor(t *testing.T) {
	args := pickArgs("/tmp/fzf.sock")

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
