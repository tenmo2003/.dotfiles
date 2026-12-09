package term

import (
	"reflect"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []Key
	}{
		{"letters", "jkgGq", []Key{Down, Up, Top, Bottom, Quit}},
		{"arrows", "\x1b[A\x1b[B\x1bOA", []Key{Up, Down, Up}},
		{"pages", "\x1b[5~\x1b[6~ \x02\x06", []Key{PageUp, PageDown, PageDown, PageUp, PageDown}},
		{"home and end", "\x1b[H\x1b[F\x1b[1~\x1b[4~", []Key{Top, Bottom, Top, Bottom}},
		{"wheel", "\x1b[<64;10;5M\x1b[<65;10;5M", []Key{WheelUp, WheelDown}},
		{"clicks are ignored", "\x1b[<0;10;5M\x1b[<0;10;5m", nil},
		{"ctrl-c quits", "\x03", []Key{Quit}},
		{"old-style mouse reports are ignored", "\x1b[M qq\x1b[M#Kkj", []Key{Down}},
		{"unknown bytes are skipped", "xz\x1b[Zj", []Key{Down}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Parse([]byte(tt.in)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Parse(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}
