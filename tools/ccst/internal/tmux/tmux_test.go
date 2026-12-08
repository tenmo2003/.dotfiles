package tmux

import "testing"

func TestParsePanes(t *testing.T) {
	out := "%1\x1fwork\x1f2\x1fclaude\x1f1\n%7\x1fmy session\x1f10\x1fzsh\x1f3\nbroken line\n"
	got := parsePanes(out)
	if len(got) != 2 {
		t.Fatalf("got %d panes, want 2", len(got))
	}
	p := got["%7"]
	if p.Session != "my session" || p.WindowIdx != 10 || p.WindowName != "zsh" || p.PaneIdx != 3 {
		t.Errorf("pane %%7 = %+v", p)
	}
}
