package view

import (
	"cmp"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode"

	"slarm/internal/session"
)

type Style struct {
	Color bool
	Width int
}

const (
	reset   = "\x1b[0m"
	bold    = "\x1b[1m"
	dim     = "\x1b[2m"
	red     = "\x1b[31m"
	green   = "\x1b[32m"
	yellow  = "\x1b[33m"
	cyan    = "\x1b[36m"
	blue    = "\x1b[34m"
	magenta = "\x1b[35m"
	onBlack = "\x1b[40m"
	inverse = "\x1b[7m"
)

func (st Style) paint(code, s string) string {
	if !st.Color {
		return s
	}
	return code + s + reset
}

func (st Style) highlight(line string) string {
	if !st.Color {
		return line
	}
	pad := strings.Repeat(" ", max(st.Width-width(stripANSI(line)), 0))
	return onBlack + strings.ReplaceAll(line, reset, reset+onBlack) + pad + reset
}

func (st Style) rule() string {
	return st.paint(dim, strings.Repeat("─", max(st.Width, 0)))
}

func (st Style) keys(pairs ...string) string {
	var b strings.Builder
	for i := 0; i+1 < len(pairs); i += 2 {
		b.WriteString(" " + st.paint(cyan, pairs[i]) + " " + st.paint(dim, pairs[i+1]) + " ")
	}
	return b.String()
}

func (st Style) State(s session.Session) string {
	label := fmt.Sprintf("%s %-7s", icon(s), stateName(s))
	switch {
	case s.Unread:
		return st.paint(bold+magenta, label)
	case s.State == session.Waiting:
		return st.paint(bold+red, label)
	case s.State == session.Running:
		return st.paint(yellow, label)
	default:
		return st.paint(green, label)
	}
}

func stateName(s session.Session) string {
	if s.Unread {
		return "done"
	}
	return s.State.String()
}

func icon(s session.Session) string {
	if s.Unread {
		return icons().done
	}
	switch s.State {
	case session.Waiting:
		return icons().waiting
	case session.Running:
		return icons().running
	default:
		return icons().idle
	}
}

func label(s session.Session) string { return cmp.Or(s.Name, s.Agent) }

func Row(s session.Session, now time.Time, st Style) string {
	loc := "-"
	if s.Pane.InTmux() {
		loc = fmt.Sprintf("%d.%d", s.Pane.WindowIdx, s.Pane.PaneIdx)
	}
	return fmt.Sprintf("%-5s  %s  %s",
		loc, pad(truncate(shortPath(s.Cwd), 40), 40), st.paint(dim, fmt.Sprintf("%-4s", Age(s.Since, now))))
}

const topicWidth = 110

func TopicLine(s session.Session, st Style) string {
	title := cmp.Or(oneLine(s.Title), oneLine(s.Name))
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

func Summary(all []session.Session, st Style) string {
	c := session.Count(all)
	unread := session.CountUnread(all)
	parts := []string{
		st.paint(bold+red, fmt.Sprintf("%d waiting", c[session.Waiting])),
		st.paint(yellow, fmt.Sprintf("%d running", c[session.Running])),
		st.paint(green, fmt.Sprintf("%d idle", c[session.Idle]-unread)),
	}
	if unread > 0 {
		parts = append([]string{st.paint(bold+magenta, fmt.Sprintf("%d done", unread))}, parts...)
	}
	return strings.Join(parts, "  ")
}

func groupCounts(ss []session.Session) string {
	c := session.Count(ss)
	unread := session.CountUnread(ss)
	var parts []string
	if unread > 0 {
		parts = append(parts, fmt.Sprintf("%d done", unread))
	}
	for _, s := range []session.State{session.Waiting, session.Running, session.Idle} {
		n := c[s]
		if s == session.Idle {
			n -= unread
		}
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, s))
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

	mouseOn  = "\x1b[?1000h\x1b[?1006h"
	mouseOff = "\x1b[?1006l\x1b[?1000l"

	EnterScreen = altScreenOn + cursorHide
	LeaveScreen = cursorShow + altScreenOff
	// MouseOn makes the terminal report the wheel (as SGR sequences) instead of scrolling itself.
	MouseOn  = mouseOn
	MouseOff = mouseOff
)

// A newline after the bottom row would scroll the screen.
func Frame(lines []string, height int) string {
	var b strings.Builder
	b.WriteString(syncBegin + cursorHome)
	for i, line := range lines {
		if i > 0 {
			b.WriteString("\r\n")
		}
		b.WriteString(clearLine + line)
	}
	if height <= 0 || len(lines) < height {
		b.WriteString("\r\n" + clearBelow)
	}
	b.WriteString(syncEnd)
	return b.String()
}
