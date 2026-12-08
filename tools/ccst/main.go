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
	"unsafe"

	"ccst/internal/claude"
	"ccst/internal/session"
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
	st.Width = termWidth()
	if !*watch {
		list(os.Stdout, st)
		return
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	fmt.Print(view.EnterScreen)
	defer fmt.Print(view.LeaveScreen)
	tick := time.NewTicker(*interval)
	defer tick.Stop()
	for {
		var buf bytes.Buffer
		st.Width = termWidth()
		list(&buf, st)
		os.Stdout.WriteString(view.Frame(buf.String()))
		select {
		case <-stop:
			return
		case <-tick.C:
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

	var lines []string
	var inTmux []session.Session
	for _, g := range session.GroupByTmux(all) {
		for _, s := range g.Sessions {
			if !s.Pane.InTmux() {
				continue
			}
			inTmux = append(inTmux, s)
			lines = append(lines, fmt.Sprintf("%s\t%-20s  %s  %s", s.Pane.ID, g.Name, st.State(s.State), view.Row(s, now, st)+"  "+view.TopicLine(s, st)))
		}
	}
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

func termWidth() int {
	var ws struct{ Row, Col, X, Y uint16 }
	for _, f := range []*os.File{os.Stdout, os.Stderr} {
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&ws)))
		if errno == 0 && ws.Col > 0 {
			return int(ws.Col)
		}
	}
	if n, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && n > 0 {
		return n
	}
	return 100
}
