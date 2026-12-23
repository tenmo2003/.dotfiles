package view

import (
	"strings"
	"time"

	"ccst/internal/session"
)

type Sidebar struct {
	offset int
}

type SidebarContent struct {
	Sessions []session.Session
	Shown    map[string]bool
	Cursor   int
	Layouts  []string
	Layout   string
	Message  string
	Height   int
}

const (
	NoRow     = -1
	textLines = 2
	rowLines  = textLines + 1
)

// Render returns the lines to draw and, for each line, the index of the session it belongs to
// or NoRow.
func (b *Sidebar) Render(c SidebarContent, now time.Time, st Style) (lines []string, owner []int) {
	var body []string
	var bodyOwner []int
	for i, s := range c.Sessions {
		row := sidebarRow(s, c.Shown[s.Pane.ID], i == c.Cursor, now, st)
		for _, line := range row {
			body, bodyOwner = append(body, line), append(bodyOwner, i)
		}
		body, bodyOwner = append(body, ""), append(bodyOwner, NoRow)
	}
	if len(c.Sessions) == 0 {
		body, bodyOwner = []string{st.paint(dim, " no Claude sessions to show")}, []int{NoRow}
	}

	header := []string{" " + Summary(c.Sessions, st), st.rule()}
	footer := []string{st.paint(yellow, " "+oneLine(c.Message)),
		st.rule(),
		layoutTabs(c.Layouts, c.Layout, st),
		st.keys("tab/1-4", "layout", "< >", "width"),
		st.keys("space", "show", "⏎", "focus", "m", "first"),
		st.keys("q", "quit, sessions go back"),
		st.paint(dim, " (killing the window ends them)")}
	room := max(c.Height-len(header)-len(footer), 1)
	b.scrollTo(c.Cursor*rowLines, len(body), room)

	add := func(ls []string, os []int) {
		for i, l := range ls {
			lines = append(lines, l)
			if os == nil {
				owner = append(owner, NoRow)
			} else {
				owner = append(owner, os[i])
			}
		}
	}
	end := min(b.offset+room, len(body))
	add(header, nil)
	add(body[b.offset:end], bodyOwner[b.offset:end])
	add(make([]string, room-(end-b.offset)), nil)
	add(footer, nil)
	if len(lines) > c.Height && c.Height > 0 {
		lines, owner = lines[:c.Height], owner[:c.Height]
	}
	return fitWidth(lines, st.Width), owner
}

func (b *Sidebar) scrollTo(line, total, room int) {
	b.offset = max(b.offset, line+rowLines-room)
	b.offset = max(min(b.offset, line, total-room), 0)
}

// NOTE: tmux refuses a command longer than about 16 kB, and the title travels in one.
const maxTitle = 500

func PanelTitle(s session.Session) string {
	for _, text := range []string{s.Title, s.LastPrompt, s.Name} {
		if title := oneLine(text); title != "" {
			return clip(title, maxTitle)
		}
	}
	return "(no title yet)"
}

func sidebarRow(s session.Session, shown, current bool, now time.Time, st Style) [textLines]string {
	marker := " "
	if current {
		marker = st.paint(bold+cyan, "▌")
	}
	box := st.paint(dim, icons().hidden)
	if shown {
		box = st.paint(cyan, icons().shown)
	}
	age := Age(s.Since, now)
	title := clip(PanelTitle(s), st.Width-width(age)-7)
	gap := strings.Repeat(" ", max(st.Width-6-width(title)-width(age), 1))
	style := ""
	if current {
		style = bold
	}
	row := [textLines]string{
		marker + box + " " + st.paint(stateColor(s), icon(s)) + " " + st.paint(style, title) + gap + st.paint(dim, age),
		marker + "    " + st.paint(blue, clip(s.Pane.Session, st.Width-6)),
	}
	if current {
		row[0], row[1] = st.highlight(row[0]), st.highlight(row[1])
	}
	return row
}

func layoutTabs(names []string, current string, st Style) string {
	var b strings.Builder
	for _, name := range names {
		switch {
		case name != current:
			b.WriteString(st.paint(dim, " "+name+" "))
		case st.Color:
			b.WriteString(st.paint(inverse+bold, " "+name+" "))
		default:
			b.WriteString("[" + name + "]")
		}
	}
	return b.String()
}
