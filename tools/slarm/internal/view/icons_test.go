package view

import (
	"os/exec"
	"testing"

	"slarm/internal/session"
)

func TestIconsAreDistinctAndOneColumnWide(t *testing.T) {
	for name, set := range map[string]iconSet{"nerd": nerdIcons, "plain": plainIcons} {
		seen := map[string]bool{}
		for _, i := range set.all() {
			if width(i) != 1 {
				t.Errorf("%s icon %q is %d columns wide", name, i, width(i))
			}
			if seen[i] {
				t.Errorf("%s icon %q is used twice", name, i)
			}
			seen[i] = true
		}
	}
}

func TestChooseIcons(t *testing.T) {
	for _, tt := range []struct {
		setting  string
		remote   bool
		nerdFont bool
		want     iconSet
	}{
		{"", false, true, nerdIcons},
		{"", false, false, plainIcons},
		{"", true, true, plainIcons},
		{"nerd", true, false, nerdIcons},
		{"plain", false, true, plainIcons},
	} {
		if chooseIcons(tt.setting, tt.remote, func() bool { return tt.nerdFont }) != tt.want {
			t.Errorf("setting %q, remote %v, nerd font %v picked the wrong set", tt.setting, tt.remote, tt.nerdFont)
		}
	}
}

func TestCharsetPatternAsksForEveryIcon(t *testing.T) {
	if got, want := charsetPattern(nerdIcons), ":charset=f06a f110 f058 f10c f0132 f0131"; got != want {
		t.Errorf("charsetPattern = %q, want %q", got, want)
	}
}

func TestIconPerState(t *testing.T) {
	for _, tt := range []struct {
		s    session.Session
		want string
	}{
		{session.Session{State: session.Waiting}, icons().waiting},
		{session.Session{State: session.Running}, icons().running},
		{session.Session{State: session.Idle}, icons().idle},
		{session.Session{State: session.Idle, Unread: true}, icons().done},
	} {
		if got := icon(tt.s); got != tt.want {
			t.Errorf("icon(%+v) = %q, want %q", tt.s, got, tt.want)
		}
	}
}

func TestFontHasNeedsEveryIcon(t *testing.T) {
	if _, err := exec.LookPath("fc-list"); err != nil {
		t.Skip("fontconfig not installed")
	}
	unassigned := nerdIcons
	unassigned.idle = "\U0010fff0"
	if fontHas(unassigned) {
		t.Error("no font has every icon of a set with an unassigned character")
	}
}
