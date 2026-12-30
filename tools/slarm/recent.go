package main

import (
	"bytes"
	"fmt"
	"iter"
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

func closedSessions() (iter.Seq[session.Session], error) {
	cfg := claude.ConfigDir()
	records, err := claude.LoadLive(filepath.Join(cfg, "sessions"), proc.Start)
	if err != nil {
		return nil, err
	}
	live := map[string]bool{}
	for _, r := range records {
		live[r.SessionID] = true
	}
	return func(yield func(session.Session) bool) {
		for c := range claude.RecentlyClosed(filepath.Join(cfg, "projects"), live) {
			if !yield(session.Session{ID: c.ID, Cwd: c.Cwd, Since: c.EndedAt,
				Title: c.Topic.Title, LastPrompt: c.Topic.LastPrompt}) {
				return
			}
		}
	}, nil
}

func recent() error {
	if _, err := exec.LookPath("fzf"); err != nil {
		return fmt.Errorf("fzf not found in PATH")
	}
	closed, err := closedSessions()
	if err != nil {
		return err
	}
	chosen, ok, err := chooseClosed(closed)
	if err != nil || !ok {
		return err
	}
	return resume(chosen)
}

func chooseClosed(closed iter.Seq[session.Session]) (chosen session.Session, ok bool, err error) {
	cmd := exec.Command("fzf", "--ansi", "--layout=reverse", "--delimiter=\t", "--with-nth=2..",
		"--bind", "change:first", "--header", "closed Claude sessions · enter: resume")
	cmd.Stderr = os.Stderr
	var out bytes.Buffer
	cmd.Stdout = &out
	rows, err := cmd.StdinPipe()
	if err != nil {
		return chosen, false, err
	}

	quit := make(chan struct{})
	defer close(quit)
	found := loadUntil(quit, closed)
	first, ok := <-found
	if !ok {
		return chosen, false, fmt.Errorf("no closed Claude sessions to resume")
	}
	if err := cmd.Start(); err != nil {
		return chosen, false, err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	now := time.Now()
	listed := map[string]session.Session{}
	list := func(s session.Session) {
		if _, dup := listed[s.ID]; !dup {
			listed[s.ID] = s
			// NOTE: a failed write only means that fzf is gone, which exited reports.
			fmt.Fprintln(rows, view.RecentRow(s, now, view.Style{Color: true}))
		}
	}
	list(first)
	for open := true; open; {
		select {
		case s, more := <-found:
			if !more {
				rows.Close()
				found = nil
				continue
			}
			list(s)
		case err := <-exited:
			if err != nil {
				return chosen, false, fzfError(err)
			}
			open = false
		}
	}

	id, _, _ := strings.Cut(strings.TrimSpace(out.String()), "\t")
	if chosen, ok = listed[id]; !ok {
		return chosen, false, fmt.Errorf("no closed session %q", id)
	}
	return chosen, true, nil
}

func loadUntil(quit <-chan struct{}, closed iter.Seq[session.Session]) <-chan session.Session {
	found := make(chan session.Session)
	go func() {
		defer close(found)
		for s := range closed {
			select {
			case found <- s:
			case <-quit:
				return
			}
		}
	}()
	return found
}

func resume(s session.Session) error {
	pane, err := tmux.OpenInProject(s.Cwd, resumeCommand(s.ID))
	if err != nil {
		return err
	}
	return tmux.Jump(pane, os.Getenv("TMUX") != "")
}

func resumeCommand(id string) string { return "claude --resume " + shellQuote(id) }
