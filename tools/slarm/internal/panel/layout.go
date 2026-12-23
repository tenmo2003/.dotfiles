package panel

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

type Layout string

const (
	Grid Layout = "grid"
	Cols Layout = "cols"
	Rows Layout = "rows"
	Main Layout = "main"
)

var Layouts = []Layout{Grid, Cols, Rows, Main}

func ParseLayout(name string) (Layout, error) {
	if l := Layout(name); slices.Contains(Layouts, l) {
		return l, nil
	}
	return "", fmt.Errorf("unknown layout %q (want grid, cols, rows or main)", name)
}

func (l Layout) Next() Layout {
	return Layouts[(slices.Index(Layouts, l)+1)%len(Layouts)]
}

const (
	DefaultSidebar = 38
	minSidebar     = 24
	minTileWidth   = 20
	minTileHeight  = 4
)

func ClampSidebar(sidebar, windowWidth int) int {
	return max(min(sidebar, windowWidth/2), minSidebar)
}

type cell struct {
	w, h, x, y int
	open       string
	kids       []cell
}

// Arrange returns the tmux layout string that puts the sidebar on the left and n tiles on its
// right. ok is false when the tiles would be too small to use.
func Arrange(l Layout, width, height, sidebar, n int) (layout string, ok bool) {
	if n < 1 {
		return "", false
	}
	sidebar = ClampSidebar(sidebar, width)
	area := cell{w: width - sidebar - 1, h: height, x: sidebar + 1}

	var tiles []cell
	switch {
	case l == Cols || (l == Main && n == 1):
		tiles = area.columns(n)
	case l == Rows:
		tiles = []cell{stack(area, area.rows(n))}
	case l == Main:
		tiles = area.columns(2)
		tiles[1] = stack(tiles[1], tiles[1].rows(n-1))
	default:
		tiles = []cell{area.grid(n)}
	}
	for _, t := range tiles {
		if !t.usable() {
			return "", false
		}
	}
	root := cell{w: width, h: height, open: "{", kids: append([]cell{{w: sidebar, h: height}}, tiles...)}
	body := root.String()
	return fmt.Sprintf("%04x,%s", checksum(body), body), true
}

func (c cell) grid(n int) cell {
	perRow := int(math.Ceil(math.Sqrt(float64(n))))
	rows := c.rows((n + perRow - 1) / perRow)
	for i, r := range rows {
		if count := min(perRow, n-i*perRow); count > 1 {
			rows[i].open, rows[i].kids = "{", r.columns(count)
		}
	}
	return stack(c, rows)
}

func stack(c cell, rows []cell) cell {
	if len(rows) == 1 {
		return rows[0]
	}
	c.open, c.kids = "[", rows
	return c
}

func (c cell) columns(n int) []cell {
	out, x := make([]cell, n), c.x
	for i, w := range share(c.w, n) {
		out[i] = cell{w: w, h: c.h, x: x, y: c.y}
		x += w + 1
	}
	return out
}

func (c cell) rows(n int) []cell {
	out, y := make([]cell, n), c.y
	for i, h := range share(c.h, n) {
		out[i] = cell{w: c.w, h: h, x: c.x, y: y}
		y += h + 1
	}
	return out
}

func share(total, n int) []int {
	free := total - (n - 1)
	out := make([]int, n)
	for i := range out {
		out[i] = free / n
		if i < free%n {
			out[i]++
		}
	}
	return out
}

func (c cell) usable() bool {
	if len(c.kids) == 0 {
		return c.w >= minTileWidth && c.h >= minTileHeight
	}
	for _, k := range c.kids {
		if !k.usable() {
			return false
		}
	}
	return true
}

func (c cell) String() string {
	size := fmt.Sprintf("%dx%d,%d,%d", c.w, c.h, c.x, c.y)
	if len(c.kids) == 0 {
		// tmux ignores the pane id here and fills the cells in pane order.
		return size + ",0"
	}
	kids := make([]string, len(c.kids))
	for i, k := range c.kids {
		kids[i] = k.String()
	}
	closing := map[string]string{"{": "}", "[": "]"}[c.open]
	return size + c.open + strings.Join(kids, ",") + closing
}

func checksum(layout string) uint16 {
	var sum uint16
	for i := range len(layout) {
		sum = sum>>1 | sum<<15
		sum += uint16(layout[i])
	}
	return sum
}
