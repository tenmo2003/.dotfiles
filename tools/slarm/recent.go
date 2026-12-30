package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"slarm/internal/claude"
	"slarm/internal/proc"
	"slarm/internal/session"
	"slarm/internal/tmux"
	"slarm/internal/view"
)

const recentLimit = 100

func closedSessions() ([]session.Session, error) {
	cfg := claude.ConfigDir()
	records, err := claude.LoadLive(filepath.Join(cfg, "sessions"), proc.Start)
	if err != nil {
		return nil, err
	}
	live := map[string]bool{}
	for _, r := range records {
		live[r.SessionID] = true
	}
	var closed []session.Session
	for _, c := range claude.RecentlyClosed(filepath.Join(cfg, "projects"), live, recentLimit) {
		closed = append(closed, session.Session{ID: c.ID, Cwd: c.Cwd, Since: c.EndedAt,
			Title: c.Topic.Title, LastPrompt: c.Topic.LastPrompt})
	}
	return closed, nil
}

func recent() error {
	if _, err := exec.LookPath("fzf"); err != nil {
		return fmt.Errorf("fzf not found in PATH")
	}
	closed, err := closedSessions()
	if err != nil {
		return err
	}
	if len(closed) == 0 {
		return fmt.Errorf("no closed Claude sessions to resume")
	}

	lines := view.RecentList(closed, time.Now(), view.Style{Color: true})
	cmd := exec.Command("fzf", "--ansi", "--layout=reverse", "--delimiter=\t", "--with-nth=2..",
		"--bind", "change:first", "--header", "closed Claude sessions · enter: resume")
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n"))
	cmd.Stderr = os.Stderr
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return fzfError(err)
	}
	id, _, _ := strings.Cut(strings.TrimSpace(out.String()), "\t")
	for _, s := range closed {
		if s.ID == id {
			return resume(s)
		}
	}
	return fmt.Errorf("no closed session %q", id)
}

func resume(s session.Session) error {
	pane, err := tmux.OpenInProject(s.Cwd, resumeCommand(s.ID))
	if err != nil {
		return err
	}
	return tmux.Jump(pane, os.Getenv("TMUX") != "")
}

func resumeCommand(id string) string { return "claude --resume " + shellQuote(id) }
