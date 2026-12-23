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
	Groups  []session.Group
	Shown   map[string]bool
	Cursor  int
	Layout  string
	Message string
	Height  int
}

const NoRow = -1

// Render returns the lines to draw and, for each line, the index of the session it belongs to
// (counting through the groups in order) or NoRow.
func (b *Sidebar) Render(c SidebarContent, now time.Time, st Style) (lines []string, owner []int) {
	var all []session.Session
	var body []string
	var bodyOwner []int
	cursorLine := 0
	for _, g := range c.Groups {
		if len(body) > 0 {
			body, bodyOwner = append(body, ""), append(bodyOwner, NoRow)
		}
		body, bodyOwner = append(body, st.paint(bold+cyan, clip(" "+g.Name, st.Width))), append(bodyOwner, NoRow)
		for _, s := range g.Sessions {
			i := len(all)
			all = append(all, s)
			if i == c.Cursor {
				cursorLine = len(body)
			}
			body = append(body, sidebarRow(s, c.Shown[s.Pane.ID], i == c.Cursor, now, st))
			bodyOwner = append(bodyOwner, i)
		}
	}
	if len(all) == 0 {
		body, bodyOwner = []string{st.paint(dim, " no Claude sessions running")}, []int{NoRow}
	}

	header := []string{" " + Summary(all, st), ""}
	footer := []string{"", st.paint(yellow, " "+oneLine(c.Message)),
		" layout " + st.paint(bold, c.Layout),
		st.paint(dim, " tab/1-4 layout  < > width"),
		st.paint(dim, " space show  ⏎ focus  m first"),
		st.paint(dim, " q quit, sessions go back"),
		st.paint(dim, " (killing the window ends them)")}
	room := max(c.Height-len(header)-len(footer), 1)
	b.scrollTo(cursorLine, len(body), room)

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
	if line <= 1 {
		line = 0
	}
	if line < b.offset {
		b.offset = line
	}
	if line >= b.offset+room {
		b.offset = line - room + 1
	}
	b.offset = min(b.offset, max(total-room, 0))
}

func sidebarRow(s session.Session, shown, current bool, now time.Time, st Style) string {
	marker := " "
	if current {
		marker = st.paint(bold+cyan, "▌")
	}
	box := st.paint(dim, "□")
	switch {
	case !s.Pane.InTmux():
		box = " "
	case shown:
		box = st.paint(cyan, "■")
	}
	title := oneLine(s.Title)
	if title == "" {
		title = oneLine(s.LastPrompt)
	}
	if title == "" {
		title = oneLine(s.Name)
	}
	if title == "" {
		title = "(no title yet)"
	}
	age := Age(s.Since, now)
	title = clip(title, st.Width-width(age)-7)
	gap := strings.Repeat(" ", max(st.Width-6-width(title)-width(age), 1))
	style := ""
	if current {
		style = bold
	} else if !s.Pane.InTmux() {
		style = dim
	}
	return marker + box + " " + st.paint(stateColor(s), icon(s)) + " " + st.paint(style, title) + gap + st.paint(dim, age)
}
