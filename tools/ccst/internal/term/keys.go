package term

import (
	"bytes"
	"regexp"
)

type Key int

const (
	Up Key = iota + 1
	Down
	WheelUp
	WheelDown
	PageUp
	PageDown
	Top
	Bottom
	Quit
)

var mouseEvent = regexp.MustCompile(`^\x1b\[<(\d+);\d+;\d+[Mm]`)

var sequences = []struct {
	seq string
	key Key
}{
	{"\x1b[A", Up}, {"\x1bOA", Up},
	{"\x1b[B", Down}, {"\x1bOB", Down},
	{"\x1b[5~", PageUp}, {"\x1b[6~", PageDown},
	{"\x1b[H", Top}, {"\x1b[1~", Top}, {"\x1bOH", Top},
	{"\x1b[F", Bottom}, {"\x1b[4~", Bottom}, {"\x1bOF", Bottom},
}

var single = map[byte]Key{
	'k': Up, 'j': Down,
	'u': PageUp, 0x02: PageUp, 'd': PageDown, 0x06: PageDown, ' ': PageDown,
	'g': Top, 'G': Bottom,
	'q': Quit, 0x03: Quit,
}

func Parse(in []byte) []Key {
	var keys []Key
	for len(in) > 0 {
		if m := mouseEvent.FindSubmatch(in); m != nil {
			switch string(m[1]) {
			case "64":
				keys = append(keys, WheelUp)
			case "65":
				keys = append(keys, WheelDown)
			}
			in = in[len(m[0]):]
			continue
		}
		if bytes.HasPrefix(in, []byte("\x1b[M")) && len(in) >= 6 {
			in = in[6:]
			continue
		}
		matched := false
		for _, s := range sequences {
			if bytes.HasPrefix(in, []byte(s.seq)) {
				keys = append(keys, s.key)
				in = in[len(s.seq):]
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		if k, ok := single[in[0]]; ok {
			keys = append(keys, k)
		}
		in = in[1:]
	}
	return keys
}
