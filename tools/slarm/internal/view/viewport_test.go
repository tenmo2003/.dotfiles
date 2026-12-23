package view

import (
	"fmt"
	"strings"
	"testing"
)

func numbered(n int) []string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprint(i + 1)
	}
	return lines
}

func TestViewportFitsWithoutFooter(t *testing.T) {
	v := Viewport{offset: 5}
	got := v.Window(numbered(3), 10, Style{Width: 80})
	if len(got) != 3 || v.offset != 0 {
		t.Errorf("Window() = %v, offset %d; want all 3 lines and offset 0", got, v.offset)
	}
}

func TestViewportScrollsAndClamps(t *testing.T) {
	lines := numbered(20)
	v := Viewport{}
	st := Style{Width: 120}

	got := v.Window(lines, 5, st)
	if len(got) != 5 || got[0] != "1" || got[3] != "4" || !strings.Contains(got[4], "lines 1–4 of 20") {
		t.Fatalf("first window = %q", got)
	}

	v.Scroll(3)
	if got := v.Window(lines, 5, st); got[0] != "4" {
		t.Errorf("after scrolling 3, top line = %q, want 4", got[0])
	}

	v.Scroll(1000)
	if v.offset != 16 {
		t.Errorf("scrolling past the end: offset %d, want 16", v.offset)
	}
	v.Top()
	v.Bottom()
	got = v.Window(lines, 5, st)
	if got[3] != "20" || v.offset != 16 {
		t.Errorf("bottom: last body line %q, offset %d; want 20 and 16", got[3], v.offset)
	}

	v.Scroll(-100)
	if got := v.Window(lines, 5, st); got[0] != "1" || v.offset != 0 {
		t.Errorf("scrolling past the top: top line %q, offset %d", got[0], v.offset)
	}

	v.Bottom()
	if got := v.Window(numbered(8), 5, st); got[3] != "8" || v.offset != 4 {
		t.Errorf("content shrank: last line %q, offset %d; want 8 and 4", got[3], v.offset)
	}
}

func TestWindowCutsLinesToTheTerminalWidth(t *testing.T) {
	st := Style{Color: true, Width: 30}
	long := st.paint(red, strings.Repeat("x", 50)) + " tail"
	var v Viewport
	for _, line := range v.Window([]string{long, "short"}, 0, st) {
		if n := width(stripANSI(line)); n > 30 {
			t.Errorf("line is %d columns, want at most 30: %q", n, line)
		}
	}
	got := v.Window([]string{long}, 0, st)[0]
	if !strings.HasPrefix(got, red) || !strings.HasSuffix(got, "…"+reset) {
		t.Errorf("cut line lost its color or its reset: %q", got)
	}
	if got := v.Window(numbered(20), 5, st); width(stripANSI(got[4])) > 30 {
		t.Errorf("footer is wider than the terminal: %q", got[4])
	}
}

func TestStripANSI(t *testing.T) {
	if got := stripANSI("\x1b[1m\x1b[31mhi\x1b[0m there\x1b[?25l"); got != "hi there" {
		t.Errorf("stripANSI() = %q", got)
	}
}
