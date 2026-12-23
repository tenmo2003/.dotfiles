package tmux

import "testing"

func TestParsePanes(t *testing.T) {
	out := "%1\x1fwork\x1f2\x1fclaude\x1f1\x1f1\x1f1\x1f1\x1f\x1fFix login\n" +
		"%7\x1fmy session\x1f10\x1fzsh\x1f3\x1f1\x1f1\x1f0\x1f\x1fFix login\n" +
		"%8\x1fwork\x1f2\x1fclaude\x1f2\x1f0\x1f1\x1f1\x1f\x1f\nbroken line\n"
	got := parsePanes(out)
	if len(got) != 3 {
		t.Fatalf("got %d panes, want 3", len(got))
	}
	p := got["%7"]
	if p.Session != "my session" || p.WindowIdx != 10 || p.WindowName != "zsh" || p.PaneIdx != 3 || p.Title != "Fix login" {
		t.Errorf("pane %%7 = %+v", p)
	}
	if !got["%1"].Visible {
		t.Error("active pane of the active window in an attached session is visible")
	}
	if got["%7"].Visible {
		t.Error("a pane in a detached session is not visible")
	}
	if got["%8"].Visible {
		t.Error("an inactive pane is not visible")
	}
}

func TestParsePanesPlacesABorrowedPaneAtItsSlot(t *testing.T) {
	out := "%1\x1fpanel\x1f9\x1fslarm\x1f2\x1f1\x1f1\x1f1\x1f%5\x1fshown\n" +
		"%5\x1fwork\x1f3\x1fclaude\x1f1\x1f1\x1f1\x1f0\x1f\x1fslot\n"
	p := parsePanes(out)["%1"]
	if p.ID != "%1" || p.Session != "work" || p.WindowIdx != 3 || p.PaneIdx != 1 || p.Title != "shown" {
		t.Errorf("borrowed pane = %+v, want it listed at work:3.1", p)
	}
	if !p.Visible {
		t.Error("visibility must come from where the pane is shown")
	}
}
