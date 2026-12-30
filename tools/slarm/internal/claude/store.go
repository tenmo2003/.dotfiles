package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Record is what Claude Code writes to ~/.claude/sessions/<pid>.json for each live session.
type Record struct {
	PID             int    `json:"pid"`
	SessionID       string `json:"sessionId"`
	Name            string `json:"name"`
	Cwd             string `json:"cwd"`
	ProcStart       string `json:"procStart"`
	Tmux            string `json:"tmux"`
	Status          string `json:"status"`
	StatusUpdatedAt int64  `json:"statusUpdatedAt"`
	StartedAt       int64  `json:"startedAt"`
	SessionSince    int64  `json:"sessionSince"`
	Entrypoint      string `json:"entrypoint"`
	Kind            string `json:"kind"`
}

// Headless reports whether the session was started by `claude -p` or the Agent SDK.
func (r Record) Headless() bool {
	return headless(r.Entrypoint)
}

func headless(entrypoint string) bool { return strings.HasPrefix(entrypoint, "sdk-") }

func (r Record) Background() bool { return r.Kind == "bg" }

// PaneID extracts "%N" from the "session:@window.%pane" tmux field.
func (r Record) PaneID() string {
	i := strings.LastIndex(r.Tmux, ".%")
	if i < 0 {
		return ""
	}
	return r.Tmux[i+1:]
}

func (r Record) StatusSince() time.Time {
	if r.StatusUpdatedAt == 0 {
		return time.Time{}
	}
	return time.UnixMilli(r.StatusUpdatedAt)
}

// NOTE: Claude sets the status within moments of opening a session, then only when a turn runs.
// SessionSince is there once a running Claude has switched sessions, as /clear and /resume do.
const openingTime = 2 * time.Second

func (r Record) OpenedAt() time.Time { return time.UnixMilli(max(r.StartedAt, r.SessionSince)) }

func (r Record) UntouchedSinceOpened() bool {
	idle := r.Status != "busy" && r.Status != "waiting"
	return idle && r.StatusSince().Before(r.OpenedAt().Add(openingTime))
}

func ConfigDir() string {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude")
}

// ProcStartFunc returns a process's start time as written in field 22 of /proc/<pid>/stat,
// or "" when the process does not exist.
type ProcStartFunc func(pid int) string

func LoadLive(dir string, procStart ProcStartFunc) ([]Record, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	var live []Record
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var r Record
		if json.Unmarshal(data, &r) != nil || r.PID == 0 {
			continue
		}
		if r.Headless() || !r.ownedBy(procStart(r.PID)) {
			continue
		}
		live = append(live, r)
	}
	return live, nil
}

// ownedBy reports whether a process with the given start time is the one that wrote r:
// a dead pid ("") or one reused by a newer process does not own the record.
func (r Record) ownedBy(procStart string) bool {
	return procStart != "" && (r.ProcStart == "" || r.ProcStart == procStart)
}
