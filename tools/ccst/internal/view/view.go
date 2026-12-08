package view

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode"

	"ccst/internal/session"
)

type Style struct{ Color bool }

const (
	reset  = "\x1b[0m"
	bold   = "\x1b[1m"
	dim    = "\x1b[2m"
	red    = "\x1b[31m"
	green  = "\x1b[32m"
	yellow = "\x1b[33m"
	cyan   = "\x1b[36m"
)

func (st Style) paint(code, s string) string {
	if !st.Color {
		return s
	}
	return code + s + reset
}

func (st Style) State(s session.State) string {
	label := fmt.Sprintf("%s %-7s", icon(s), s)
	switch s {
	case session.Waiting:
		return st.paint(bold+red, label)
	case session.Running:
		return st.paint(yellow, label)
	default:
		return st.paint(green, label)
	}
}

func icon(s session.State) string {
	switch s {
	case session.Waiting:
		return "!"
	case session.Running:
		return "●"
	default:
		return "○"
	}
}

func List(w io.Writer, groups []session.Group, all []session.Session, now time.Time, st Style) {
	if len(all) == 0 {
		fmt.Fprintln(w, "no Claude sessions running")
		return
	}
	fmt.Fprintln(w, Summary(all, st))
	for _, g := range groups {
		fmt.Fprintf(w, "\n%s %s\n", st.paint(bold+cyan, g.Name), st.paint(dim, groupCounts(g.Sessions)))
		for _, s := range g.Sessions {
			fmt.Fprintf(w, "  %s  %s\n", st.State(s.State), Row(s, now, st))
			if topic := TopicLine(s, st); topic != "" {
				fmt.Fprintf(w, "             %s\n", topic)
			}
		}
	}
}

func Row(s session.Session, now time.Time, st Style) string {
	loc := "-"
	if s.Pane.InTmux() {
		loc = fmt.Sprintf("%d.%d", s.Pane.WindowIdx, s.Pane.PaneIdx)
	}
	return fmt.Sprintf("%-5s  %-24s  %-40s  %s",
		loc, truncate(s.Name, 24), truncate(shortPath(s.Cwd), 40), st.paint(dim, Age(s.Since, now)))
}

const topicWidth = 110

func TopicLine(s session.Session, st Style) string {
	title := oneLine(s.Title)
	prompt := oneLine(s.LastPrompt)
	switch {
	case title == "" && prompt == "":
		return ""
	case prompt == "":
		return st.paint(bold, clip(title, topicWidth))
	case title == "":
		return st.paint(dim, "› "+clip(prompt, topicWidth-2))
	}
	title = clip(title, topicWidth/2)
	rest := topicWidth - len([]rune(title)) - 4
	return st.paint(bold, title) + st.paint(dim, "  › "+clip(prompt, rest))
}

func oneLine(s string) string {
	printable := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && !unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(printable), " ")
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func Summary(all []session.Session, st Style) string {
	c := session.Count(all)
	return fmt.Sprintf("%s  %s  %s",
		st.paint(bold+red, fmt.Sprintf("%d waiting", c[session.Waiting])),
		st.paint(yellow, fmt.Sprintf("%d running", c[session.Running])),
		st.paint(green, fmt.Sprintf("%d idle", c[session.Idle])))
}

func groupCounts(ss []session.Session) string {
	c := session.Count(ss)
	var parts []string
	for _, s := range []session.State{session.Waiting, session.Running, session.Idle} {
		if c[s] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", c[s], s))
		}
	}
	return strings.Join(parts, " · ")
}

func Age(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

func shortPath(p string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if p == home {
			return "~"
		}
		if strings.HasPrefix(p, home+"/") {
			return "~" + p[len(home):]
		}
	}
	return p
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return "…" + string(r[len(r)-n+1:])
}

const (
	altScreenOn  = "\x1b[?1049h"
	altScreenOff = "\x1b[?1049l"
	cursorHide   = "\x1b[?25l"
	cursorShow   = "\x1b[?25h"
	cursorHome   = "\x1b[H"
	clearLine    = "\x1b[2K"
	clearBelow   = "\x1b[J"
	syncBegin    = "\x1b[?2026h"
	syncEnd      = "\x1b[?2026l"

	EnterScreen = altScreenOn + cursorHide
	LeaveScreen = cursorShow + altScreenOff
)

func Frame(content string) string {
	var b strings.Builder
	b.WriteString(syncBegin + cursorHome)
	for _, line := range strings.Split(strings.TrimSuffix(content, "\n"), "\n") {
		b.WriteString(clearLine + line + "\r\n")
	}
	b.WriteString(clearBelow + syncEnd)
	return b.String()
}
