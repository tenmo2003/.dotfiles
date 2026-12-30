package view

import (
	"fmt"
	"strings"
	"time"

	"slarm/internal/session"
)

func RecentRow(s session.Session, now time.Time, st Style) string {
	return s.ID + "\t" + strings.Join([]string{
		st.paint(dim, fmt.Sprintf("%-4s", Age(s.Since, now))),
		fmt.Sprintf("%-40s", truncate(shortPath(s.Cwd), 40)),
		TopicLine(s, st),
	}, "  ")
}
