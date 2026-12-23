// Package agent keeps the state that agents other than Claude Code report about themselves,
// one file per process.
package agent

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"slarm/internal/seen"
)

type Status string

const (
	Running Status = "running"
	Waiting Status = "waiting"
	Idle    Status = "idle"
	Ended   Status = "ended"
)

func ParseStatus(s string) (Status, error) {
	switch st := Status(s); st {
	case Running, Waiting, Idle, Ended:
		return st, nil
	}
	return "", fmt.Errorf("unknown state %q (want running, waiting, idle or ended)", s)
}

// Process is the agent a report comes from; ProcStart tells it from a later one with its pid.
type Process struct {
	Agent     string `json:"agent"`
	PID       int    `json:"pid"`
	ProcStart string `json:"procStart"`
}

type Event struct {
	Status    Status
	SessionID string
	Cwd       string
	Pane      string
	Prompt    string
	Title     string
	Resumed   bool
	Subagent  bool
}

type Record struct {
	Process
	SessionID   string `json:"sessionId"`
	Cwd         string `json:"cwd"`
	Pane        string `json:"pane"`
	Status      Status `json:"status"`
	SinceMs     int64  `json:"since"`
	Resumed     bool   `json:"resumed"`
	TurnOver    bool   `json:"turnOver"`
	OwnTitle    string `json:"title"`
	FirstPrompt string `json:"firstPrompt"`
	LastPrompt  string `json:"lastPrompt"`
}

func (r Record) Since() time.Time { return time.UnixMilli(r.SinceMs) }

func (r Record) ID() string {
	if r.SessionID != "" {
		return r.SessionID
	}
	return fmt.Sprintf("%s-%d-%s", r.Agent, r.PID, r.ProcStart)
}

func (r Record) Title() string {
	title := cmp.Or(r.OwnTitle, r.FirstPrompt)
	if title == "" && r.Resumed {
		return "(resumed session)"
	}
	return title
}

const maxPrompt = 500

func (r Record) after(e Event, p Process, now time.Time) (next Record, open bool) {
	sameProcess := r.Process == p
	if sameProcess && r.SessionID == "" {
		r.SessionID = e.SessionID
	}
	sameSession := sameProcess && (e.SessionID == "" || e.SessionID == r.SessionID)
	if e.Status == Ended {
		// NOTE: an agent may end a session long after it switched to another one.
		return r, sameProcess && !sameSession
	}
	if !sameSession {
		r = Record{Process: p, SessionID: e.SessionID}
	}
	if !e.Subagent {
		r.TurnOver = e.Status == Idle
	} else {
		e.Prompt = ""
		// NOTE: a subagent may outlive the turn that started it, and nothing tells when it ends.
		if e.Status == Running && r.TurnOver {
			e.Status = Idle
		}
		if e.Status == Idle && r.Status == Idle {
			return r, true
		}
	}
	r.OwnTitle = cmp.Or(e.Title, r.OwnTitle)
	r.Resumed = r.Resumed || e.Resumed
	turnFinishedAgain := e.Status == Idle && r.Status == Idle
	if e.Status != r.Status || turnFinishedAgain {
		r.SinceMs = now.UnixMilli()
	}
	r.Status, r.Cwd, r.Pane = e.Status, e.Cwd, e.Pane
	if prompt := []rune(e.Prompt); len(prompt) > 0 {
		r.LastPrompt = string(prompt[:min(len(prompt), maxPrompt)])
		if r.FirstPrompt == "" {
			r.FirstPrompt = r.LastPrompt
		}
	}
	return r, true
}

type procStartFunc func(pid int) string

func Save(dir string, p Process, e Event, now time.Time, procStart procStartFunc) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	defer seen.Lock(filepath.Join(dir, "records"))()
	removeDead(dir, procStart)
	path := filepath.Join(dir, strconv.Itoa(p.PID)+".json")
	prev, _ := read(path)
	next, open := prev.after(e, p, now)
	if !open {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func LoadLive(dir string, procStart procStartFunc) []Record {
	var live []Record
	for _, path := range paths(dir) {
		if r, err := read(path); err == nil && r.alive(procStart) {
			live = append(live, r)
		}
	}
	return live
}

func (r Record) alive(procStart procStartFunc) bool {
	start := procStart(r.PID)
	return start != "" && start == r.ProcStart
}

func removeDead(dir string, procStart procStartFunc) {
	for _, path := range paths(dir) {
		if r, err := read(path); err == nil && !r.alive(procStart) {
			os.Remove(path)
		}
	}
}

func paths(dir string) []string {
	found, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	return found
}

func read(path string) (Record, error) {
	var r Record
	data, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return Record{}, err
	}
	return r, nil
}
