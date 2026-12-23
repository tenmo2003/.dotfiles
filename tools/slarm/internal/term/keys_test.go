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

func TestEvents(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []Event
	}{
		{"characters", "1\r", []Event{{Char: '1'}, {Char: '\r'}}},
		{"a click reports its row once", "\x1b[<0;10;5M\x1b[<0;10;5m", []Event{{Key: Click, Row: 5}}},
		{"other buttons are ignored", "\x1b[<2;10;5M", nil},
		{"unknown sequences do not leak characters", "\x1b[1;5D\x1b[Z\x1bOPm", []Event{{Char: 'm'}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Events([]byte(tt.in)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Events(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestSplitUnfinishedKeepsSequencesWhole(t *testing.T) {
	in := "j\x1b[<65;12;20M\x1b[A\x1bOB\x1b[M#Kk\x1b[5~k"
	want := Events([]byte(in))
	for cut := range len(in) + 1 {
		whole, rest := SplitUnfinished([]byte(in[:cut]))
		got := append(Events(whole), Events(append(rest, in[cut:]...))...)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("cut at %d: %v, want %v", cut, got, want)
		}
	}
}
