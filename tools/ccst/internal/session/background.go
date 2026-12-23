package session

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// PlaceBackground gives each background session the pane it is being viewed in. It returns the
// sessions to list and, apart from them, the viewers: the Claudes that run in those panes only to
// display a background session.
//
// NOTE: Claude's session records do not say which background session a pane shows, so it is
// matched by the pane title, and placed only when a single session fits.
func PlaceBackground(all []Session) (listed, viewers []Session) {
	out := slices.Clone(all)
	isViewer := map[int]bool{}
	for _, visible := range []bool{true, false} {
		for i, s := range all {
			if s.Pane.Visible != visible || !s.canBeViewer() {
				continue
			}
			if shown, ok := viewedBy(s, all); ok && !out[shown].Pane.InTmux() {
				out[shown].Pane = s.Pane
				isViewer[i] = true
			}
		}
	}
	for i, s := range out {
		if isViewer[i] {
			viewers = append(viewers, s)
		} else {
			listed = append(listed, s)
		}
	}
	return listed, viewers
}

func (s Session) canBeViewer() bool {
	return s.IsClaude() && !s.Background && s.Pane.InTmux() && s.State == Idle && (s.MovedOn || s.blank())
}

func viewedBy(viewer Session, all []Session) (index int, ok bool) {
	title := viewer.Pane.Title
	if title == "" {
		return 0, false
	}
	index = -1
	for i, s := range all {
		if !s.Background || s.Cwd != viewer.Cwd || (s.Name != title && s.Name != withoutStatusSymbol(title)) {
			continue
		}
		if index >= 0 {
			return 0, false
		}
		index = i
	}
	return index, index >= 0
}

func withoutStatusSymbol(title string) string {
	symbol, rest, found := strings.Cut(title, " ")
	r, size := utf8.DecodeRuneInString(symbol)
	if found && size == len(symbol) && r > unicode.MaxASCII && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
		return rest
	}
	return title
}
