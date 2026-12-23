package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"slarm/internal/agent"
	"slarm/internal/plugin"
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
	title := fs.String("title", "", "the agent's own title for the session")
	cwd := fs.String("cwd", "", "the session's directory (default: the current one)")
	pid := fs.Int("pid", 0, "the agent's process id (default: found by its name)")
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
	if *pid == 0 {
		var ok bool
		if *pid, _, ok = proc.Ancestor(os.Getpid(), *name); !ok {
			return fmt.Errorf("not started by %s", *name)
		}
	}
	if *cwd == "" {
		*cwd, _ = os.Getwd()
	}
	return saveReport(*name, *pid, agent.Event{Status: status, SessionID: *id, Cwd: *cwd, Prompt: *prompt, Title: *title})
}

const daemonHelp = "slarm cannot tell which window this session is in, because Codex runs its hooks in a " +
	"shared background server. To list Codex sessions, run: " +
	"codex features disable daemon_auto_start; codex app-server daemon stop"

func runHook(args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) != 1 || !agent.Hooked(args[0]) {
		return fmt.Errorf("usage: slarm hook codex|qwen")
	}
	name := args[0]
	event, ok, err := agent.HookEvent(stdin)
	if err != nil || !ok {
		return err
	}
	pid, agentArgs, ok := proc.Ancestor(os.Getpid(), name)
	if !ok {
		return fmt.Errorf("not started by %s", name)
	}
	if agent.SharedDaemon(name, agentArgs) && event.Prompt != "" {
		// NOTE: codex shows this field to the user, but not what a failing hook prints.
		return json.NewEncoder(stdout).Encode(map[string]string{"systemMessage": daemonHelp})
	}
	if agent.Headless(name, agentArgs) {
		return nil
	}
	return saveReport(name, pid, event)
}

func printPlugin(args []string, w io.Writer) error {
	source, ok := "", false
	if len(args) == 1 {
		source, ok = plugin.For(args[0])
	}
	if !ok {
		return fmt.Errorf("usage: slarm plugin omp|opencode")
	}
	_, err := io.WriteString(w, source)
	return err
}

func saveReport(name string, pid int, e agent.Event) error {
	e.Pane = os.Getenv("TMUX_PANE")
	p := agent.Process{Agent: name, PID: pid, ProcStart: proc.Start(pid)}
	if p.ProcStart == "" {
		return fmt.Errorf("no process %d", pid)
	}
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
