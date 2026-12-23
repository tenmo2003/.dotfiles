package panel

import (
	"strings"
	"testing"
)

func TestArrangeShapes(t *testing.T) {
	tests := []struct {
		layout Layout
		n      int
		want   string
	}{
		{Grid, 1, "200x50,0,0{38x50,0,0,0,161x50,39,0,0}"},
		{Grid, 3, "200x50,0,0{38x50,0,0,0,161x50,39,0[161x25,39,0{80x25,39,0,0,80x25,120,0,0},161x24,39,26,0]}"},
		{Cols, 2, "200x50,0,0{38x50,0,0,0,80x50,39,0,0,80x50,120,0,0}"},
		{Rows, 2, "200x50,0,0{38x50,0,0,0,161x50,39,0[161x25,39,0,0,161x24,39,26,0]}"},
		{Main, 1, "200x50,0,0{38x50,0,0,0,161x50,39,0,0}"},
		{Main, 2, "200x50,0,0{38x50,0,0,0,80x50,39,0,0,80x50,120,0,0}"},
		{Main, 3, "200x50,0,0{38x50,0,0,0,80x50,39,0,0,80x50,120,0[80x25,120,0,0,80x24,120,26,0]}"},
	}
	for _, tt := range tests {
		got, ok := Arrange(tt.layout, 200, 50, 38, tt.n)
		_, body, _ := strings.Cut(got, ",")
		if !ok || body != tt.want {
			t.Errorf("%s/%d = %q, %v\nwant %q", tt.layout, tt.n, body, ok, tt.want)
		}
	}
}

func TestChecksumMatchesTmux(t *testing.T) {
	if got := checksum("159x48,0,0{79x48,0,0,79x48,80,0}"); got != 0xbb62 {
		t.Errorf("checksum = %04x, want bb62 (the example in tmux(1))", got)
	}
}

func TestArrangeRefusesUnusableTiles(t *testing.T) {
	for _, tt := range []struct{ w, h, n int }{{200, 50, 0}, {200, 50, 8}, {40, 50, 1}} {
		if got, ok := Arrange(Cols, tt.w, tt.h, 38, tt.n); ok {
			t.Errorf("Arrange(cols, %+v) = %q, want refusal", tt, got)
		}
	}
	if _, ok := Arrange(Grid, 200, 50, 38, 8); !ok {
		t.Error("eight tiles fit a 200x50 grid")
	}
}

func TestLayoutNamesAndCycle(t *testing.T) {
	l := Grid
	for range Layouts {
		if got, err := ParseLayout(string(l)); err != nil || got != l {
			t.Errorf("ParseLayout(%q) = %q, %v", l, got, err)
		}
		l = l.Next()
	}
	if l != Grid {
		t.Errorf("cycling every layout ends on %q, want grid", l)
	}
	if _, err := ParseLayout("spiral"); err == nil {
		t.Error("ParseLayout accepts an unknown name")
	}
}

func TestArrangeTileSizeLimits(t *testing.T) {
	tests := []struct {
		name    string
		layout  Layout
		w, h, n int
		want    bool
	}{
		{"exactly the minimum width", Cols, 38 + 1 + 2*minTileWidth + 1, 50, 2, true},
		{"one column short", Cols, 38 + 1 + 2*minTileWidth, 50, 2, false},
		{"exactly the minimum height", Rows, 200, 2*minTileHeight + 1, 2, true},
		{"one row short", Rows, 200, 2 * minTileHeight, 2, false},
	}
	for _, tt := range tests {
		if _, ok := Arrange(tt.layout, tt.w, tt.h, 38, tt.n); ok != tt.want {
			t.Errorf("%s: ok = %v, want %v", tt.name, ok, tt.want)
		}
	}
}

func TestClampSidebar(t *testing.T) {
	for _, tt := range []struct{ sidebar, window, want int }{{38, 200, 38}, {200, 100, 50}, {10, 200, minSidebar}, {38, 40, minSidebar}} {
		if got := ClampSidebar(tt.sidebar, tt.window); got != tt.want {
			t.Errorf("ClampSidebar(%d, %d) = %d, want %d", tt.sidebar, tt.window, got, tt.want)
		}
	}
}
