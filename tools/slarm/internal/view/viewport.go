package view

import (
	"fmt"
	"strings"
)

type Viewport struct {
	offset int
	total  int
	body   int
}

func (v *Viewport) Scroll(delta int) { v.offset = v.clamp(v.offset + delta) }

func (v *Viewport) Top() { v.offset = 0 }

func (v *Viewport) Bottom() { v.offset = v.clamp(v.total) }

func (v *Viewport) clamp(offset int) int {
	return min(max(offset, 0), max(v.total-v.body, 0))
}

func (v *Viewport) Window(lines []string, height int, st Style) []string {
	v.total = len(lines)
	if height < 2 || len(lines) <= height {
		v.body, v.offset = len(lines), 0
		return fitWidth(lines, st.Width)
	}
	v.body = height - 1
	v.offset = v.clamp(v.offset)
	visible := append([]string{}, lines[v.offset:v.offset+v.body]...)
	return fitWidth(append(visible, v.footer(st)), st.Width)
}

// fitWidth cuts lines wider than the terminal, which would otherwise wrap onto extra rows
// and push the frame off screen.
func fitWidth(lines []string, cols int) []string {
	if cols <= 0 {
		return lines
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = clipANSI(l, cols)
	}
	return out
}

func (v *Viewport) footer(st Style) string {
	text := fmt.Sprintf(" q quit  ·  ↑↓ j/k wheel  ·  PgUp/PgDn  ·  g/G top/bottom  ·  lines %d–%d of %d",
		v.offset+1, v.offset+v.body, v.total)
	return st.paint(dim, text)
}

func SplitLines(content string) []string {
	return strings.Split(strings.TrimSuffix(content, "\n"), "\n")
}
