package view

import (
	"strings"
	"unicode"
)

// cells is how many terminal columns a rune takes: 0 for combining marks (decomposed accents),
// 2 for East Asian wide characters and emoji, 1 otherwise.
func cells(r rune) int {
	switch {
	case unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || r == 0x200D:
		return 0
	case r >= 0x1100 && r <= 0x115F,
		r >= 0x2E80 && r <= 0xA4CF,
		r >= 0xAC00 && r <= 0xD7A3,
		r >= 0xF900 && r <= 0xFAFF,
		r >= 0xFE30 && r <= 0xFE4F,
		r >= 0xFF00 && r <= 0xFF60,
		r >= 0xFFE0 && r <= 0xFFE6,
		r >= 0x1F300 && r <= 0x1F6FF,
		r >= 0x1F900 && r <= 0x1FAFF,
		r >= 0x20000 && r <= 0x3FFFD:
		return 2
	}
	return 1
}

func width(s string) int {
	n := 0
	for _, r := range s {
		n += cells(r)
	}
	return n
}

func pad(s string, n int) string { return s + strings.Repeat(" ", max(0, n-width(s))) }

// clip keeps the start of s within n columns, marking a cut with "…".
func clip(s string, n int) string {
	if width(s) <= n {
		return s
	}
	if n < 1 {
		return ""
	}
	out, used := []rune{}, 0
	for _, r := range s {
		if used+cells(r) > n-1 {
			break
		}
		out = append(out, r)
		used += cells(r)
	}
	return string(out) + "…"
}

// truncate keeps the end of s within n columns, marking a cut with "…"; for paths.
func truncate(s string, n int) string {
	if width(s) <= n {
		return s
	}
	if n < 1 {
		return ""
	}
	rs := []rune(s)
	start, used := len(rs), 0
	for start > 0 && used+cells(rs[start-1]) <= n-1 {
		start--
		used += cells(rs[start])
	}
	return "…" + string(rs[start:])
}

// clipANSI is clip for text containing color escape sequences: they take no columns, are kept,
// and a reset is added when the text is cut so the color does not leak.
func clipANSI(s string, n int) string {
	if width(stripANSI(s)) <= n {
		return s
	}
	var b strings.Builder
	used := 0
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		if rs[i] == 0x1b {
			j := i + 1
			for j < len(rs) && !(rs[j] >= '@' && rs[j] <= '~' && j > i+1) {
				j++
			}
			b.WriteString(string(rs[i:min(j+1, len(rs))]))
			i = j
			continue
		}
		if used+cells(rs[i]) > n-1 {
			break
		}
		b.WriteRune(rs[i])
		used += cells(rs[i])
	}
	b.WriteString("…" + reset)
	return b.String()
}

func stripANSI(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		if rs[i] == 0x1b {
			j := i + 1
			for j < len(rs) && !(rs[j] >= '@' && rs[j] <= '~' && j > i+1) {
				j++
			}
			i = j
			continue
		}
		b.WriteRune(rs[i])
	}
	return b.String()
}
