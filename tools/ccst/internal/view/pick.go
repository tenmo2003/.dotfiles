package view

import (
	"fmt"
	"time"

	"ccst/internal/session"
)

// PickList renders the tmux sessions as tab-separated fzf input: a header row (summary) followed
// by one row per session, each starting with its pane id. ok is false when nothing is left to list.
func PickList(all []session.Session, now time.Time, st Style) (lines []string, ok bool) {
	var inTmux []session.Session
	group := map[string]string{}
	for _, g := range session.GroupByTmux(all) {
		for _, s := range g.Sessions {
			if s.Pane.InTmux() && !untouched(s) {
				inTmux = append(inTmux, s)
				group[s.Pane.ID] = g.Name
			}
		}
	}
	if len(inTmux) == 0 {
		return nil, false
	}
	session.SortByRecent(inTmux)
	session.UnreadFirst(inTmux)

	lines = append(lines, "\t"+Summary(inTmux, st))
	for _, s := range inTmux {
		lines = append(lines, fmt.Sprintf("%s\t%-20s  %s  %s", s.Pane.ID, group[s.Pane.ID], st.State(s), Row(s, now, st)+"  "+TopicLine(s, st)))
	}
	return lines, true
}

func untouched(s session.Session) bool {
	return s.State == session.Idle && s.Title == "" && s.LastPrompt == ""
}
