package view

import (
	"strings"
	"time"

	"slarm/internal/session"
)

const (
	minNameWidth = 20
	maxNameWidth = 32
)

// PickList renders the tmux sessions as tab-separated fzf input: a header row (summary) followed
// by one row per session, each starting with its pane id. ok is false when nothing is left to list.
func PickList(all []session.Session, now time.Time, st Style) (lines []string, ok bool) {
	var inTmux []session.Session
	for _, s := range session.ByAttention(all) {
		if s.Pickable() {
			inTmux = append(inTmux, s)
		}
	}
	if len(inTmux) == 0 {
		return nil, false
	}

	nameWidth := minNameWidth
	for _, s := range inTmux {
		nameWidth = min(max(nameWidth, width(s.Pane.Session)), maxNameWidth)
	}

	lines = append(lines, "\t"+Summary(inTmux, st))
	for _, s := range inTmux {
		row := []string{pad(clip(s.Pane.Session, nameWidth), nameWidth), st.State(s), Row(s, now, st)}
		if name := customName(s); name != "" {
			row = append(row, st.paint(blue, name))
		}
		row = append(row, TopicLine(s, st))
		lines = append(lines, s.Pane.ID+"\t"+strings.Join(row, "  "))
	}
	return lines, true
}

// NOTE: Claude Code names a session after its title, so only a name given by hand differs from it.
func customName(s session.Session) string {
	name, title := oneLine(s.Name), oneLine(s.Title)
	if title == "" || name == title {
		return ""
	}
	return clip(name, 24)
}
