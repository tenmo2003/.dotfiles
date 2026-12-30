package tmux

import (
	"path/filepath"
	"strings"
)

func ProjectSession(dir string) string {
	return strings.NewReplacer(".", "_", ":", "_").Replace(filepath.Base(dir))
}

// NOTE: the command is typed rather than given to tmux as the window's command, so it runs with
// the user's interactive PATH and aliases and leaves a shell behind when it exits.
func OpenInProject(dir, command string) (paneID string, err error) {
	name := ProjectSession(dir)
	open := []string{"new-session", "-d", "-s", literal(name)}
	if _, err := run("has-session", "-t", "="+name); err == nil {
		open = []string{"new-window", "-t", "=" + name + ":"}
	}
	paneID, err = run(append(open, "-c", literal(dir), "-P", "-F", "#{pane_id}")...)
	if err != nil {
		return "", err
	}
	if _, err := run("send-keys", "-t", paneID, "-l", command); err != nil {
		return "", err
	}
	_, err = run("send-keys", "-t", paneID, "Enter")
	return paneID, err
}

// NOTE: tmux expands #{...} and #X formats in the names and directories it is given.
func literal(s string) string { return strings.ReplaceAll(s, "#", "##") }
