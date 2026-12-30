package view

import (
	"fmt"
	"strings"
	"time"

	"slarm/internal/session"
)

func RecentList(closed []session.Session, now time.Time, st Style) []string {
	lines := make([]string, 0, len(closed))
	for _, s := range closed {
		row := []string{
			st.paint(dim, fmt.Sprintf("%-4s", Age(s.Since, now))),
			fmt.Sprintf("%-40s", truncate(shortPath(s.Cwd), 40)),
			TopicLine(s, st),
		}
		lines = append(lines, s.ID+"\t"+strings.Join(row, "  "))
	}
	return lines
}
