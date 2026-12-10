package tmux

import "testing"

func TestParsePanes(t *testing.T) {
	out := "%1\x1fwork\x1f2\x1fclaude\x1f1\x1f1\x1f1\x1f1\n" +
		"%7\x1fmy session\x1f10\x1fzsh\x1f3\x1f1\x1f1\x1f0\n" +
		"%8\x1fwork\x1f2\x1fclaude\x1f2\x1f0\x1f1\x1f1\nbroken line\n"
	got := parsePanes(out)
	if len(got) != 3 {
		t.Fatalf("got %d panes, want 3", len(got))
	}
	p := got["%7"]
	if p.Session != "my session" || p.WindowIdx != 10 || p.WindowName != "zsh" || p.PaneIdx != 3 {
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
