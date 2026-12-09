package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"ccst/internal/claude"
	"ccst/internal/session"
	"ccst/internal/term"
	"ccst/internal/tmux"
	"ccst/internal/view"
)

const usage = `usage:
  ccst [-w] [-n interval]   list Claude sessions grouped by tmux session (-w: keep refreshing)
  ccst pick                 choose a session with fzf and jump to its pane
`

func main() {
	if len(os.Args) > 1 && os.Args[1] == "pick" {
		if err := pick(); err != nil {
			fmt.Fprintln(os.Stderr, "ccst:", err)
			os.Exit(1)
		}
		return
	}

	fs := flag.NewFlagSet("ccst", flag.ExitOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	watch := fs.Bool("w", false, "keep refreshing")
	interval := fs.Duration("n", 2*time.Second, "refresh interval for -w")
	noColor := fs.Bool("no-color", false, "disable colors")
	fs.Parse(os.Args[1:])
	if *interval <= 0 {
		fmt.Fprintln(os.Stderr, "ccst: -n must be positive")
		os.Exit(2)
	}

	st := view.Style{Color: !*noColor && os.Getenv("NO_COLOR") == "" && isTerminal(os.Stdout)}
	st.Width, _ = termSize()
	if !*watch {
		list(os.Stdout, st)
		return
	}
	watchLoop(st, *interval)
}

func watchLoop(st view.Style, interval time.Duration) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGWINCH)

	keys := make(chan []term.Key)
	screen := view.EnterScreen
	if restore, err := term.MakeRaw(os.Stdin.Fd()); err == nil {
		defer restore()
		screen += view.MouseOn
		defer fmt.Print(view.MouseOff)
		go readKeys(keys)
	}
	fmt.Print(screen)
	defer fmt.Print(view.LeaveScreen)

	tick := time.NewTicker(interval)
	defer tick.Stop()

	var vp view.Viewport
	var lines []string
	refresh := func() {
		var buf bytes.Buffer
		list(&buf, st)
		lines = view.SplitLines(buf.String())
	}
	st.Width, _ = termSize()
	refresh()
	for {
		var height int
		st.Width, height = termSize()
		os.Stdout.WriteString(view.Frame(vp.Window(lines, height, st), height))

		select {
		case sig := <-signals:
			if sig != syscall.SIGWINCH {
				return
			}
			st.Width, _ = termSize()
			refresh()
		case <-tick.C:
			refresh()
		case ks := <-keys:
			page := max(height-2, 1)
			for _, k := range ks {
				switch k {
				case term.Quit:
					return
				case term.Up:
					vp.Scroll(-1)
				case term.Down:
					vp.Scroll(1)
				case term.WheelUp:
					vp.Scroll(-3)
				case term.WheelDown:
					vp.Scroll(3)
				case term.PageUp:
					vp.Scroll(-page)
				case term.PageDown:
					vp.Scroll(page)
				case term.Top:
					vp.Top()
				case term.Bottom:
					vp.Bottom()
				}
			}
		}
	}
}

func readKeys(out chan<- []term.Key) {
	buf := make([]byte, 256)
	for {
		n, err := os.Stdin.Read(buf)
		if err != nil {
			return
		}
		if ks := term.Parse(buf[:n]); len(ks) > 0 {
			out <- ks
		}
	}
}

func list(w io.Writer, st view.Style) {
	all, err := collect()
	if err != nil {
		fmt.Fprintln(w, "ccst:", err)
		return
	}
	view.List(w, session.GroupByTmux(all), all, time.Now(), st)
}

func collect() ([]session.Session, error) {
	cfg := claude.ConfigDir()
	records, err := claude.LoadLive(filepath.Join(cfg, "sessions"), claude.ProcStart)
	if err != nil {
		return nil, err
	}
	panes := tmux.Panes()
	sessions := make([]session.Session, 0, len(records))
	for _, r := range records {
		topic := claude.FindTopic(filepath.Join(cfg, "projects"), r.SessionID)
		s := session.Session{PID: r.PID, Name: r.Name, Cwd: r.Cwd, Since: r.StatusSince(),
			Title: topic.Title, LastPrompt: topic.LastPrompt}
		screen := ""
		if p, ok := panes[r.PaneID()]; ok {
			s.Pane = p
			screen = tmux.Capture(p.ID)
		}
		s.State = session.Classify(r.Status, screen)
		sessions = append(sessions, s)
	}
	return sessions, nil
}

func pick() error {
	if _, err := exec.LookPath("fzf"); err != nil {
		return fmt.Errorf("fzf not found in PATH")
	}
	all, err := collect()
	if err != nil {
		return err
	}
	st := view.Style{Color: true}
	now := time.Now()

	type entry struct {
		group string
		s     session.Session
	}
	var entries []entry
	for _, g := range session.GroupByTmux(all) {
		for _, s := range g.Sessions {
			if s.Pane.InTmux() {
				entries = append(entries, entry{g.Name, s})
			}
		}
	}
	recent := make([]session.Session, len(entries))
	for i, e := range entries {
		recent[i] = e.s
	}
	session.SortByRecent(recent)
	groupOf := map[string]string{}
	for _, e := range entries {
		groupOf[e.s.Pane.ID] = e.group
	}

	var lines []string
	for _, s := range recent {
		lines = append(lines, fmt.Sprintf("%s\t%-20s  %s  %s", s.Pane.ID, groupOf[s.Pane.ID], st.State(s.State), view.Row(s, now, st)+"  "+view.TopicLine(s, st)))
	}
	inTmux := recent

	if len(lines) == 0 {
		return fmt.Errorf("no Claude sessions in tmux")
	}

	cmd := exec.Command("fzf", "--ansi", "--no-sort", "--layout=reverse",
		"--delimiter=\t", "--with-nth=2..", "--header", view.Summary(inTmux, st),
		"--preview", "tmux capture-pane -ep -t {1} | grep -v '^\\s*$' | tail -n \"$FZF_PREVIEW_LINES\"",
		"--preview-window", "down,60%,border-top")
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n"))
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok && (exit.ExitCode() == 1 || exit.ExitCode() == 130) {
			return nil
		}
		return fmt.Errorf("fzf: %w", err)
	}
	paneID, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\t")
	return tmux.Jump(paneID, os.Getenv("TMUX") != "")
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func termSize() (cols, rows int) {
	for _, f := range []*os.File{os.Stdout, os.Stderr} {
		if c, r := term.Size(f.Fd()); c > 0 {
			return c, r
		}
	}
	cols = 100
	if n, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && n > 0 {
		cols = n
	}
	return cols, 0
}
