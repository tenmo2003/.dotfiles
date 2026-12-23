package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"slarm/internal/agent"
	"slarm/internal/proc"
	"slarm/internal/seen"
	"slarm/internal/session"
)

func agentsDir() string { return filepath.Join(filepath.Dir(seen.DefaultPath()), "agents") }

var agentName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

func runReport(args []string) error {
	fs := flag.NewFlagSet("slarm report", flag.ContinueOnError)
	name := fs.String("agent", "", "the agent's program name")
	state := fs.String("state", "", "running, waiting, idle or ended")
	id := fs.String("session", "", "the agent's own session id")
	prompt := fs.String("prompt", "", "the prompt just sent")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if !agentName.MatchString(*name) {
		return fmt.Errorf("-agent needs a program name, not %q", *name)
	}
	if *name == "claude" {
		return fmt.Errorf("Claude Code sessions are found without reports")
	}
	status, err := agent.ParseStatus(*state)
	if err != nil {
		return err
	}
	pid, _, ok := proc.Ancestor(os.Getpid(), *name)
	if !ok {
		return fmt.Errorf("not started by %s", *name)
	}
	cwd, _ := os.Getwd()
	return saveReport(*name, pid, agent.Event{Status: status, SessionID: *id, Cwd: cwd, Prompt: *prompt})
}

func runHook(args []string, stdin io.Reader) error {
	if len(args) != 1 || args[0] != agent.Codex {
		return fmt.Errorf("usage: slarm hook codex")
	}
	event, ok, err := agent.CodexEvent(stdin)
	if err != nil || !ok {
		return err
	}
	pid, codexArgs, ok := proc.Ancestor(os.Getpid(), agent.Codex)
	if !ok {
		return fmt.Errorf("not started by codex")
	}
	if agent.CodexHeadless(codexArgs) {
		return nil
	}
	return saveReport(agent.Codex, pid, event)
}

func saveReport(name string, pid int, e agent.Event) error {
	e.Pane = os.Getenv("TMUX_PANE")
	p := agent.Process{Agent: name, PID: pid, ProcStart: proc.Start(pid)}
	return agent.Save(agentsDir(), p, e, time.Now(), proc.Start)
}

func reportedSessions(panes map[string]session.Pane) []session.Session {
	var out []session.Session
	for _, r := range agent.LoadLive(agentsDir(), proc.Start) {
		out = append(out, session.Session{Agent: r.Agent, PID: r.PID, ID: r.ID(), Cwd: r.Cwd, Pane: panes[r.Pane],
			State: reportedState(r.Status), Since: r.Since(), Title: r.Title(), LastPrompt: r.LastPrompt})
	}
	return out
}

func reportedState(s agent.Status) session.State {
	switch s {
	case agent.Running:
		return session.Running
	case agent.Waiting:
		return session.Waiting
	default:
		return session.Idle
	}
}
