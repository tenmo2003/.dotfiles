package view

import (
	"fmt"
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
		lines = append(lines, fmt.Sprintf("%s\t%-20s  %s  %s", s.Pane.ID, s.Pane.Session, st.State(s), Row(s, now, st)+"  "+TopicLine(s, st)))
	}
	return lines, true
}
