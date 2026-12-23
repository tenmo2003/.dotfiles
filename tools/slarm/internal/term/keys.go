package term

import (
	"bytes"
	"regexp"
	"strconv"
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
	Click
)

var mouseEvent = regexp.MustCompile(`^\x1b\[<(\d+);\d+;(\d+)([Mm])`)

var unknownSequence = regexp.MustCompile(`^\x1b(\[[0-9;?]*[@-~]|O.)`)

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

// Event is one thing the user did: a named Key, a plain Char, or a Click on a 1-based Row.
type Event struct {
	Key  Key
	Char byte
	Row  int
}

func Parse(in []byte) []Key {
	var keys []Key
	for _, e := range Events(in) {
		if k, ok := single[e.Char]; ok {
			keys = append(keys, k)
		} else if e.Key != 0 && e.Key != Click {
			keys = append(keys, e.Key)
		}
	}
	return keys
}

var unfinishedSequence = regexp.MustCompile(`(?s)\x1b(O|\[[<0-9;?]*|\[M.{0,2})?$`)

// SplitUnfinished cuts off an escape sequence whose end has not been read yet. Parsing its
// halves separately would turn them into plain characters.
func SplitUnfinished(in []byte) (whole, rest []byte) {
	if at := unfinishedSequence.FindIndex(in); at != nil {
		return in[:at[0]], in[at[0]:]
	}
	return in, nil
}

func Events(in []byte) []Event {
	var events []Event
next:
	for len(in) > 0 {
		if m := mouseEvent.FindSubmatch(in); m != nil {
			switch string(m[1]) {
			case "0":
				if m[3][0] == 'M' {
					row, _ := strconv.Atoi(string(m[2]))
					events = append(events, Event{Key: Click, Row: row})
				}
			case "64":
				events = append(events, Event{Key: WheelUp})
			case "65":
				events = append(events, Event{Key: WheelDown})
			}
			in = in[len(m[0]):]
			continue
		}
		if bytes.HasPrefix(in, []byte("\x1b[M")) && len(in) >= 6 {
			in = in[6:]
			continue
		}
		for _, s := range sequences {
			if bytes.HasPrefix(in, []byte(s.seq)) {
				events = append(events, Event{Key: s.key})
				in = in[len(s.seq):]
				continue next
			}
		}
		if m := unknownSequence.Find(in); m != nil {
			in = in[len(m):]
			continue
		}
		events = append(events, Event{Char: in[0]})
		in = in[1:]
	}
	return events
}
