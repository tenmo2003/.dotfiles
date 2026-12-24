package view

import (
	"fmt"
	"strings"
	"time"

	"slarm/internal/session"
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

	lines = append(lines, "\t"+Summary(inTmux, st))
	for _, s := range inTmux {
		row := []string{fmt.Sprintf("%-20s", s.Pane.Session), st.State(s), Row(s, now, st)}
		for _, tag := range nonEmpty(s.Agent, customName(s)) {
			row = append(row, st.paint(blue, tag))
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
