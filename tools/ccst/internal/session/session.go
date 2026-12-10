package session

import (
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
}

func (p Pane) InTmux() bool { return p.ID != "" }

type Session struct {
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

func UnreadFirst(sessions []Session) {
	sort.SliceStable(sessions, func(i, j int) bool {
		return sessions[i].Unread && !sessions[j].Unread
	})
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

// Dialogs Claude Code draws in place of the prompt box when it needs the user:
// tool permission prompts, AskUserQuestion, plan approval.
var waitingMarkers = []string{
	"Do you want to",
	"Would you like to proceed",
	"Enter to select",
	"Esc to cancel",
}

const screenTail = 25

// Classify decides a session's state from the status Claude Code reports ("busy"/"idle")
// and the visible text of its pane. Claude Code reports nothing for "waiting on the user",
// so a dialog on screen overrides the reported status.
func Classify(reported, screen string) State {
	if screen != "" && showsDialog(screen) {
		return Waiting
	}
	if reported == "busy" {
		return Running
	}
	return Idle
}

func showsDialog(screen string) bool {
	lines := nonEmptyLines(screen)
	if hasPromptBox(lines) {
		return false
	}
	if len(lines) > screenTail {
		lines = lines[len(lines)-screenTail:]
	}
	for _, l := range lines {
		for _, m := range waitingMarkers {
			if strings.Contains(l, m) {
				return true
			}
		}
	}
	return false
}

// hasPromptBox reports whether the normal input box (a rule, a "❯ ..." line, more lines of
// typed text, a closing rule) is drawn, which means no dialog is open even if the transcript
// above quotes a marker.
func hasPromptBox(lines []string) bool {
	for i := 0; i+1 < len(lines); i++ {
		if !isRule(lines[i]) || !strings.HasPrefix(strings.TrimSpace(lines[i+1]), "❯") {
			continue
		}
		for _, l := range lines[i+2:] {
			if isRule(l) {
				return true
			}
		}
	}
	return false
}

func isRule(line string) bool {
	t := strings.TrimSpace(line)
	return len(t) > 0 && strings.Trim(t, "─") == ""
}

func nonEmptyLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}
