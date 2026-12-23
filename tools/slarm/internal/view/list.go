package view

import (
	"fmt"
	"io"
	"strings"
	"time"

	"slarm/internal/session"
)

const (
	minWidth   = 40
	cardIndent = "  "
	bar        = "┃"
	badgeWidth = 11
)

func List(w io.Writer, groups []session.Group, all []session.Session, now time.Time, st Style) {
	if len(all) == 0 {
		fmt.Fprintln(w, "no agent sessions running")
		return
	}
	cols := max(st.Width, minWidth)
	fmt.Fprintf(w, " %s\n", Summary(all, st))
	for _, g := range groups {
		fmt.Fprintf(w, "\n%s\n", groupHeader(g, cols, st))
		for _, s := range g.Sessions {
			fmt.Fprintln(w)
			for _, line := range card(s, now, cols, st) {
				fmt.Fprintln(w, line)
			}
		}
	}
}

func groupHeader(g session.Group, cols int, st Style) string {
	counts := " " + groupCounts(g.Sessions)
	name := " " + clip(g.Name, cols-width("━━")-width(counts)-5) + " "
	fill := max(cols-width("━━")-width(name)-width(counts), 3)
	return st.paint(dim, "━━") + st.paint(bold+cyan, name) + st.paint(dim, strings.Repeat("━", fill)+counts)
}

func card(s session.Session, now time.Time, cols int, st Style) []string {
	color := stateColor(s)
	edge := cardIndent + st.paint(color, bar) + " "
	contentWidth := cols - width(cardIndent+bar+" ") - badgeWidth
	blank := strings.Repeat(" ", badgeWidth)

	where := strings.Join(nonEmpty(location(s), Age(s.Since, now)), " · ")
	titleWidth := contentWidth - width(where) - 2
	title, titleStyle := oneLine(s.Title), bold
	if title == "" {
		title, titleStyle = "(no title yet)", dim
	}
	title = clip(title, titleWidth)
	gap := strings.Repeat(" ", max(contentWidth-width(title)-width(where), 2))
	lines := []string{edge + badge(s, st) + st.paint(titleStyle, title) + gap + st.paint(dim, where)}

	if prompt := oneLine(s.LastPrompt); prompt != "" {
		lines = append(lines, edge+blank+st.paint(dim, "› "+clip(prompt, contentWidth-2)))
	}
	meta := strings.Join(nonEmpty(shortPath(s.Cwd), label(s)), "  ·  ")
	lines = append(lines, edge+blank+st.paint(dim, truncate(meta, contentWidth)))
	return lines
}

func badge(s session.Session, st Style) string {
	label := fmt.Sprintf("%-*s", badgeWidth, icon(s)+" "+stateName(s))
	style := stateColor(s)
	if s.State == session.Waiting || s.Unread {
		style += bold
	}
	return st.paint(style, label)
}

func stateColor(s session.Session) string {
	if s.Unread {
		return magenta
	}
	switch s.State {
	case session.Waiting:
		return red
	case session.Running:
		return yellow
	default:
		return green
	}
}

func location(s session.Session) string {
	if !s.Pane.InTmux() {
		return ""
	}
	return fmt.Sprintf("%d.%d", s.Pane.WindowIdx, s.Pane.PaneIdx)
}

func nonEmpty(parts ...string) []string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
