package tmux

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

// A borrowed pane is swapped with a slot: a placeholder pane that keeps its place in the
// window it came from. Both facts live on the borrowed pane as tmux options, so it can be
// returned even after the panel that borrowed it has died.
const (
	optSidebar = "@ccst_sidebar"
	optSlot    = "@ccst_slot"
	optHome    = "@ccst_home"
	optTitle   = "@ccst_title"
)

type Tile struct {
	ID       string
	Borrowed bool
}

type PanelWindow struct {
	ID            string
	Width, Height int
	Sidebar       int
	Zoomed        bool
	Tiles         []Tile
}

func run(args ...string) (string, error) {
	out, err := exec.Command("tmux", append([]string{"-u"}, args...)...).Output()
	text := strings.TrimRight(string(out), "\n")
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return text, fmt.Errorf("tmux %s: %s", args[0], strings.TrimSpace(string(exit.Stderr)))
		}
		return text, fmt.Errorf("tmux %s: %w", args[0], err)
	}
	return text, nil
}

func query(args []string, fields ...string) ([][]string, error) {
	out, err := run(append(args, "-F", strings.Join(fields, sep))...)
	if err != nil {
		return nil, err
	}
	var rows [][]string
	for _, line := range strings.Split(out, "\n") {
		if f := strings.Split(line, sep); len(f) == len(fields) {
			rows = append(rows, f)
		}
	}
	return rows, nil
}

func FindSidebar() (string, error) {
	rows, err := query([]string{"list-panes", "-a"}, "#{pane_id}", "#{"+optSidebar+"}")
	if err != nil {
		return "", err
	}
	for _, r := range rows {
		if r[1] != "" {
			return r[0], nil
		}
	}
	return "", nil
}

func OpenPanel(command string, env ...string) (sidebar string, err error) {
	args := []string{"new-window", "-d", "-n", "ccst", "-P", "-F", "#{pane_id}"}
	for _, e := range env {
		args = append(args, "-e", e)
	}
	return run(append(args, command)...)
}

// NOTE: options are compared with "" because tmux takes "0", its default session name, as false.
const borderFormat = "#{?pane_active,#[fg=black#,bg=green#,bold],#[fg=cyan#,bg=black]}" +
	" #{?" + optSidebar + ",ccst,#{?#{!=:#{" + optHome + "},},#{" + optHome + "},#{session_name}}} " +
	"#[default]#{?" + optSidebar + ",,#[fg=white] #{?#{!=:#{" + optTitle + "},},#{q/h:" + optTitle + "},#{pane_title}} }"

func SetupPanel(sidebar string) error {
	_, err := run("set-option", "-p", "-t", sidebar, optSidebar, "1", ";",
		"set-option", "-w", "-t", sidebar, "pane-border-status", "top", ";",
		"set-option", "-w", "-t", sidebar, "pane-border-lines", "heavy", ";",
		"set-option", "-w", "-t", sidebar, "pane-border-style", "fg=brightblack", ";",
		"set-option", "-w", "-t", sidebar, "pane-active-border-style", "fg=green", ";",
		"set-option", "-w", "-t", sidebar, "pane-border-format", borderFormat)
	return err
}

func Panel(sidebar string) (PanelWindow, error) {
	rows, err := query([]string{"list-panes", "-t", sidebar},
		"#{pane_id}", "#{window_width}", "#{window_height}", "#{pane_width}", "#{"+optSlot+"}", "#{window_zoomed_flag}", "#{window_id}")
	if err != nil {
		return PanelWindow{}, err
	}
	if len(rows) > 0 && rows[0][0] != sidebar {
		if _, err := run("swap-pane", "-d", "-s", sidebar, "-t", rows[0][0]); err != nil {
			return PanelWindow{}, err
		}
		return Panel(sidebar)
	}
	var w PanelWindow
	for _, r := range rows {
		if r[0] == sidebar {
			w.Width, _ = strconv.Atoi(r[1])
			w.Height, _ = strconv.Atoi(r[2])
			w.Sidebar, _ = strconv.Atoi(r[3])
			w.Zoomed = r[5] == "1"
			w.ID = r[6]
			continue
		}
		w.Tiles = append(w.Tiles, Tile{ID: r[0], Borrowed: r[4] != ""})
	}
	return w, nil
}

func SelectLayout(sidebar, layout string) error {
	_, err := run("select-layout", "-t", sidebar, layout)
	return err
}

func Focus(paneID string) error {
	_, err := run("select-pane", "-t", paneID)
	return err
}

func SetTitle(paneID, title string) error {
	// NOTE: tmux ends the command at an argument whose last character is an unescaped ";".
	if rest, ok := strings.CutSuffix(title, ";"); ok {
		title = rest + `\;`
	}
	_, err := run("set-option", "-p", "-t", paneID, optTitle, title)
	return err
}

func SwapTiles(a, b string) error {
	_, err := run("swap-pane", "-d", "-s", a, "-t", b)
	return err
}

func SendKey(paneID, key string) error {
	_, err := run("send-keys", "-t", paneID, "-l", key)
	return err
}

// NOTE: send this in the same tmux command as the pane move: tmux redraws and resizes panes
// after each command it receives.
type Arrangement struct {
	Sidebar string
	Layout  string
}

func (a Arrangement) command() []string {
	if a.Layout == "" {
		return nil
	}
	return []string{";", "select-layout", "-t", a.Sidebar, a.Layout}
}

func Borrow(paneID, slotCommand string, to Arrangement) error {
	rows, err := query([]string{"list-panes", "-t", paneID}, "#{pane_id}", "#{session_name}", "#{"+optSlot+"}")
	if err != nil {
		return err
	}
	home := ""
	for _, r := range rows {
		if r[0] == paneID {
			if r[2] != "" {
				return fmt.Errorf("pane %s is already in a panel", paneID)
			}
			home = r[1]
		}
	}
	w, err := Panel(to.Sidebar)
	if err != nil {
		return err
	}
	last := to.Sidebar
	if len(w.Tiles) > 0 {
		last = w.Tiles[len(w.Tiles)-1].ID
	}

	// NOTE: tmux cannot pass the new slot's id along the command, so the swap targets the active pane.
	move := append([]string{"split-window", "-h", "-t", last, "-P", "-F", "#{pane_id}", slotCommand, ";",
		"set-option", "-p", "-t", paneID, optHome, home, ";",
		"swap-pane", "-d", "-Z", "-s", paneID, "-t", w.ID, ";",
		"select-pane", "-t", to.Sidebar}, to.command()...)
	slot, err := run(move...)
	if slot == "" && err != nil && len(w.Tiles) > 0 {
		// The last tile may be too small to split; an even layout gives it room.
		if _, err := run("select-layout", "-t", to.Sidebar, "tiled"); err != nil {
			return err
		}
		slot, err = run(move...)
	}
	if slot == "" {
		return err
	}
	if err != nil && !inPanel(to.Sidebar, paneID) {
		run("kill-pane", "-t", slot)
		run("set-option", "-pu", "-t", paneID, optHome)
		return err
	}
	_, setErr := run("set-option", "-p", "-t", paneID, optSlot, slot)
	return errors.Join(err, setErr)
}

func inPanel(sidebar, paneID string) bool {
	w, err := Panel(sidebar)
	return err == nil && slices.ContainsFunc(w.Tiles, func(t Tile) bool { return t.ID == paneID })
}

func Return(paneID string, left Arrangement) error {
	rows, err := query([]string{"list-panes", "-a"}, "#{pane_id}", "#{"+optSlot+"}", "#{"+optHome+"}")
	if err != nil {
		return err
	}
	alive, slot, home := map[string]bool{}, "", ""
	for _, r := range rows {
		alive[r[0]] = true
		if r[0] == paneID {
			slot, home = r[1], r[2]
		}
	}
	if slot == "" {
		return fmt.Errorf("pane %s is not borrowed", paneID)
	}
	forget := []string{";", "set-option", "-pu", "-t", paneID, optSlot, ";", "set-option", "-pu", "-t", paneID, optHome,
		";", "set-option", "-pu", "-t", paneID, optTitle}
	if alive[slot] {
		args := append([]string{"swap-pane", "-d", "-Z", "-s", paneID, "-t", slot}, forget...)
		args = append(args, ";", "kill-pane", "-t", slot)
		_, err := run(append(args, left.command()...)...)
		return err
	}
	if _, err := run("has-session", "-t", "="+home); err == nil {
		args := append([]string{"break-pane", "-d", "-s", paneID, "-t", "=" + home + ":"}, forget...)
		_, err := run(append(args, left.command()...)...)
		return err
	}
	seat, err := run("new-session", "-d", "-s", home, "-P", "-F", "#{pane_id}")
	if err != nil {
		return err
	}
	args := append([]string{"swap-pane", "-d", "-s", paneID, "-t", seat}, forget...)
	args = append(args, ";", "kill-pane", "-t", seat)
	_, err = run(append(args, left.command()...)...)
	return err
}

func ReturnAll() error {
	rows, err := query([]string{"list-panes", "-a"}, "#{pane_id}", "#{"+optSlot+"}")
	if err != nil {
		return err
	}
	var errs []error
	done := map[string]bool{}
	for _, r := range rows {
		if r[1] != "" && !done[r[0]] {
			done[r[0]] = true
			errs = append(errs, Return(r[0], Arrangement{}))
		}
	}
	return errors.Join(errs...)
}

func HoldsSlot(slot, paneID string) (bool, error) {
	rows, err := query([]string{"list-panes", "-a"}, "#{pane_id}", "#{"+optSlot+"}")
	if err != nil {
		return false, err
	}
	for _, r := range rows {
		if r[0] == paneID {
			return r[1] == slot, nil
		}
	}
	return false, nil
}
