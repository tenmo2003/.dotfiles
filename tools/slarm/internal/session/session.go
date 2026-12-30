package session

import (
	"slices"
	"sort"
	"strings"
	"time"
)

type State int

const (
	Idle State = iota
	Running
	Waiting
)

func (s State) String() string {
	switch s {
	case Running:
		return "running"
	case Waiting:
		return "waiting"
	default:
		return "idle"
	}
}

type Pane struct {
	ID         string
	Session    string
	WindowIdx  int
	WindowName string
	PaneIdx    int
	Visible    bool
	Title      string
}

func (p Pane) InTmux() bool { return p.ID != "" }

type Session struct {
	Agent      string
	PID        int
	ID         string
	Name       string
	Cwd        string
	Pane       Pane
	State      State
	Since      time.Time
	Title      string
	LastPrompt string
	Unread     bool
	Background bool
	MovedOn    bool
	Untouched  bool
}

// IsClaude holds for sessions with no Agent: only other agents have to name themselves.
func (s Session) IsClaude() bool { return s.Agent == "" }

func (s Session) Pickable() bool {
	return s.Pane.InTmux() && !s.blank()
}

func (s Session) NeedsAttention() bool {
	return s.State == Waiting || s.Unread
}

func (s Session) Matches(query string) bool {
	text := strings.ToLower(strings.Join([]string{s.Title, s.LastPrompt, s.Name, s.Agent, s.Pane.Session, s.Cwd}, "\n"))
	for _, word := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(text, word) {
			return false
		}
	}
	return true
}

func (s Session) blank() bool {
	return s.State == Idle && s.Title == "" && s.LastPrompt == ""
}

type Group struct {
	Name     string
	Sessions []Session
}

const outsideTmux = "(outside tmux)"

func GroupByTmux(sessions []Session) []Group {
	byName := map[string][]Session{}
	for _, s := range sessions {
		name := outsideTmux
		if s.Pane.InTmux() {
			name = s.Pane.Session
		}
		byName[name] = append(byName[name], s)
	}

	groups := make([]Group, 0, len(byName))
	for name, ss := range byName {
		sort.Slice(ss, func(i, j int) bool {
			a, b := ss[i].Pane, ss[j].Pane
			if a.WindowIdx != b.WindowIdx {
				return a.WindowIdx < b.WindowIdx
			}
			if a.PaneIdx != b.PaneIdx {
				return a.PaneIdx < b.PaneIdx
			}
			return ss[i].PID < ss[j].PID
		})
		groups = append(groups, Group{Name: name, Sessions: ss})
	}
	sort.Slice(groups, func(i, j int) bool {
		if (groups[i].Name == outsideTmux) != (groups[j].Name == outsideTmux) {
			return groups[j].Name == outsideTmux
		}
		return groups[i].Name < groups[j].Name
	})
	return groups
}

// SortByRecent orders sessions by last status change, newest first; sessions with no
// known time go last. The sort is stable so ties keep their incoming order.
func SortByRecent(sessions []Session) {
	sort.SliceStable(sessions, func(i, j int) bool {
		a, b := sessions[i].Since, sessions[j].Since
		if a.IsZero() != b.IsZero() {
			return b.IsZero()
		}
		return a.After(b)
	})
}

func IsUnread(state State, since, seenAt time.Time) bool {
	return state == Idle && !since.IsZero() && since.After(seenAt)
}

func MostPressingFirst(sessions []Session) {
	slices.SortStableFunc(sessions, func(a, b Session) int { return a.urgency() - b.urgency() })
}

func (s Session) urgency() int {
	switch {
	case s.Unread:
		return 0
	case s.State == Waiting:
		return 1
	case s.State == Running:
		return 2
	default:
		return 3
	}
}

func ByAttention(all []Session) []Session {
	var out []Session
	for _, g := range GroupByTmux(all) {
		out = append(out, g.Sessions...)
	}
	SortByRecent(out)
	MostPressingFirst(out)
	return out
}

func CountUnread(sessions []Session) int {
	n := 0
	for _, s := range sessions {
		if s.Unread {
			n++
		}
	}
	return n
}

func Count(sessions []Session) map[State]int {
	c := map[State]int{}
	for _, s := range sessions {
		c[s.State]++
	}
	return c
}

func Classify(reported string) State {
	switch reported {
	case "waiting":
		return Waiting
	case "busy":
		return Running
	default:
		return Idle
	}
}
