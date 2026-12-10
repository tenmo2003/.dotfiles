package tmux

import (
	"os"
	"os/exec"
	"strconv"
	"strings"

	"ccst/internal/session"
)

const sep = "\x1f"

func Panes() map[string]session.Pane {
	format := strings.Join([]string{"#{pane_id}", "#{session_name}", "#{window_index}", "#{window_name}", "#{pane_index}", "#{pane_active}", "#{window_active}", "#{session_attached}"}, sep)
	out, err := exec.Command("tmux", "list-panes", "-a", "-F", format).Output()
	if err != nil {
		return map[string]session.Pane{}
	}
	return parsePanes(string(out))
}

func parsePanes(out string) map[string]session.Pane {
	panes := map[string]session.Pane{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.Split(line, sep)
		if len(f) != 8 {
			continue
		}
		win, _ := strconv.Atoi(f[2])
		idx, _ := strconv.Atoi(f[4])
		attached, _ := strconv.Atoi(f[7])
		panes[f[0]] = session.Pane{ID: f[0], Session: f[1], WindowIdx: win, WindowName: f[3], PaneIdx: idx,
			Visible: f[5] == "1" && f[6] == "1" && attached > 0}
	}
	return panes
}

func Capture(paneID string) string {
	out, err := exec.Command("tmux", "capture-pane", "-p", "-t", paneID).Output()
	if err != nil {
		return ""
	}
	return string(out)
}

func Jump(paneID string, insideTmux bool) error {
	if insideTmux {
		return exec.Command("tmux", "switch-client", "-t", paneID).Run()
	}
	if err := exec.Command("tmux", "select-window", "-t", paneID).Run(); err != nil {
		return err
	}
	if err := exec.Command("tmux", "select-pane", "-t", paneID).Run(); err != nil {
		return err
	}
	cmd := exec.Command("tmux", "attach-session", "-t", paneID)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
