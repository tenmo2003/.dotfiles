package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"slarm/internal/claude"
	"slarm/internal/proc"
	"slarm/internal/seen"
	"slarm/internal/session"
	"slarm/internal/term"
	"slarm/internal/tmux"
	"slarm/internal/view"
)

const usage = `usage:
  slarm [-w] [-n interval]  list agent sessions grouped by tmux session (-w: keep refreshing)
  slarm pick                choose a session with fzf (auto-refreshing) and jump to its pane
                            (ctrl-d: toggle done on the highlighted session,
                            ctrl-r: switch to slarm recent, which also opens when none is running)
  slarm recent              choose a closed Claude session with fzf and resume it in a new window
                            of the tmux session named after its directory
  slarm done <pane>         toggle done on the session in a tmux pane (e.g. %3)
  slarm panel [-layout grid|cols|rows|main]
                            open a tmux window with every session in a sidebar and the chosen
                            ones side by side; layout, width and choice are remembered
                            (? lists its keys; quit with q: killing the window ends the sessions shown in it)
  slarm hook codex|qwen     record a session's state; add it as a command hook for
                            SessionStart, UserPromptSubmit, PreToolUse, PermissionRequest,
                            PostToolUse, Stop and SessionEnd, plus
                            Interrupt in ~/.codex/hooks.json, or
                            PostToolUseFailure, StopFailure and Notification in ~/.qwen/settings.json
                            (codex also needs: codex features disable daemon_auto_start)
  slarm plugin omp|opencode print a plugin that does the same; save it as
                            ~/.omp/agent/extensions/slarm.ts or ~/.config/opencode/plugins/slarm/tui.js
                            (create that folder first; opencode needs v2)
  slarm report -agent name -state running|waiting|idle|ended [-session id] [-prompt text]
               [-title text] [-cwd dir] [-pid n]
                            the same for any other agent, called from one of its own hooks

  Claude Code sessions are found without any setup.

  SLARM_ICONS=nerd|plain    force Nerd Font icons or plain symbols; by default Nerd Font icons
                            are used when such a font is installed (never over SSH)
`

func main() {
	if len(os.Args) > 1 && os.Args[1] == "pick" {
		if err := pick(); err != nil {
			fmt.Fprintln(os.Stderr, "slarm:", err)
			os.Exit(1)
		}
		return
	}

	if len(os.Args) > 1 && os.Args[1] == "done" {
		if len(os.Args) != 3 {
			fmt.Fprint(os.Stderr, usage)
			os.Exit(2)
		}
		if err := flagDone(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, "slarm:", err)
			os.Exit(1)
		}
		return
	}

	if len(os.Args) > 1 {
		var run func() error
		switch arg := strings.Join(os.Args[2:], " "); os.Args[1] {
		case "recent":
			run = recent
		case "panel":
			run = func() error { return openPanel(os.Args[2:]) }
		case "hook":
			run = func() error { return runHook(os.Args[2:], os.Stdin, os.Stdout) }
		case "plugin":
			run = func() error { return printPlugin(os.Args[2:], os.Stdout) }
		case "report":
			run = func() error { return runReport(os.Args[2:]) }
		case "panel-sidebar":
			run = func() error { return runSidebar(arg) }
		case "panel-slot":
			run = func() error { return runSlot(arg) }
		}
		if run != nil {
			if err := run(); err != nil {
				fmt.Fprintln(os.Stderr, "slarm:", err)
				os.Exit(1)
			}
			return
		}
	}

	if len(os.Args) > 1 && os.Args[1] == "pick-list" {
		lines, err := pickLines()
		if err != nil {
			os.Exit(1)
		}
		fmt.Println(strings.Join(lines, "\n"))
		return
	}

	fs := flag.NewFlagSet("slarm", flag.ExitOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	watch := fs.Bool("w", false, "keep refreshing")
	interval := fs.Duration("n", 2*time.Second, "refresh interval for -w")
	noColor := fs.Bool("no-color", false, "disable colors")
	fs.Parse(os.Args[1:])
	if *interval <= 0 {
		fmt.Fprintln(os.Stderr, "slarm: -n must be positive")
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
		go readInput(term.Parse, keys)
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

func readInput[T any](parse func([]byte) []T, out chan<- []T) {
	reads := make(chan []byte)
	go func() {
		defer close(reads)
		buf := make([]byte, 256)
		for {
			n, err := os.Stdin.Read(buf)
			if err != nil {
				return
			}
			reads <- bytes.Clone(buf[:n])
		}
	}()
	parseInput(reads, parse, out)
}

// NOTE: Esc sends the byte that also starts every escape sequence, so only a pause after it
// tells the key apart.
const escapeWait = 50 * time.Millisecond

func parseInput[T any](reads <-chan []byte, parse func([]byte) []T, out chan<- []T) {
	var pending []byte
	send := func(in []byte) {
		if events := parse(in); len(events) > 0 {
			out <- events
		}
	}
	for {
		var escape <-chan time.Time
		if string(pending) == "\x1b" {
			escape = time.After(escapeWait)
		}
		select {
		case in, ok := <-reads:
			if !ok {
				return
			}
			whole, rest := term.SplitUnfinished(append(pending, in...))
			pending = bytes.Clone(rest)
			send(whole)
		case <-escape:
			send(pending)
			pending = nil
		}
	}
}

func list(w io.Writer, st view.Style) {
	all, err := collect()
	if err != nil {
		fmt.Fprintln(w, "slarm:", err)
		return
	}
	view.List(w, session.GroupByTmux(all), all, time.Now(), st)
}

func trackSeen(store *seen.Store, existed bool, sessions []session.Session, now time.Time) {
	for i, s := range sessions {
		if existed && !(s.Untouched && !store.Known(s.ID)) {
			store.Observe(s.ID, s.Pane.Visible, now)
		} else {
			store.Mark(s.ID, now)
		}
		sessions[i].Unread = session.IsUnread(s.State, s.Since, store.SeenAt(s.ID))
	}
}

func collect() ([]session.Session, error) {
	cfg := claude.ConfigDir()
	records, err := claude.LoadLive(filepath.Join(cfg, "sessions"), proc.Start)
	if err != nil {
		return nil, err
	}
	panes := tmux.Panes()
	unlock := seen.Lock(seen.DefaultPath())
	defer unlock()
	store, existed := seen.Load(seen.DefaultPath())
	now := time.Now()
	live := map[string]bool{}
	sessions := make([]session.Session, 0, len(records))
	for _, r := range records {
		topic := claude.FindTopic(filepath.Join(cfg, "projects"), r.SessionID)
		s := session.Session{PID: r.PID, ID: r.SessionID, Name: r.Name, Cwd: r.Cwd, Since: r.StatusSince(),
			Title: topic.Title, LastPrompt: topic.LastPrompt, Background: r.Background(), MovedOn: topic.MovedOn}
		if last := topic.LastMessageAt; r.UntouchedSinceOpened() && !last.IsZero() {
			s.Untouched = true
			if last.Before(r.OpenedAt()) {
				s.Since = last
			}
		}
		if p, ok := panes[r.PaneID()]; ok {
			s.Pane = p
		}
		s.State = session.Classify(r.Status)
		live[r.SessionID] = true
		sessions = append(sessions, s)
	}
	for _, s := range reportedSessions(panes) {
		live[s.ID] = true
		sessions = append(sessions, s)
	}
	sessions, viewers := session.PlaceBackground(sessions)
	trackSeen(store, existed, viewers, now)
	trackSeen(store, existed, sessions, now)
	store.Prune(live)
	store.Save()
	return sessions, nil
}

func markSeen(paneID string) {
	all, err := collect()
	if err != nil {
		return
	}
	unlock := seen.Lock(seen.DefaultPath())
	defer unlock()
	store, _ := seen.Load(seen.DefaultPath())
	for _, s := range all {
		if s.Pane.ID == paneID {
			store.Mark(s.ID, time.Now())
		}
	}
	store.Save()
}

func flagDone(paneID string) error {
	all, err := collect()
	if err != nil {
		return err
	}
	target, err := flaggable(all, paneID)
	if err != nil {
		return err
	}
	unlock := seen.Lock(seen.DefaultPath())
	defer unlock()
	store, _ := seen.Load(seen.DefaultPath())
	toggleDone(store, target, time.Now())
	return store.Save()
}

func toggleDone(store *seen.Store, target []session.Session, now time.Time) {
	done := session.CountUnread(target) > 0
	for _, s := range target {
		if done {
			store.Mark(s.ID, now)
		} else {
			store.Flag(s.ID, s.Pane.Visible)
		}
	}
}

func flaggable(all []session.Session, paneID string) ([]session.Session, error) {
	var target []session.Session
	for _, s := range all {
		if s.Pane.ID != paneID {
			continue
		}
		if s.State != session.Idle {
			return nil, fmt.Errorf("session in pane %s is still %s", paneID, s.State)
		}
		target = append(target, s)
	}
	if len(target) == 0 {
		return nil, fmt.Errorf("no agent session in pane %s", paneID)
	}
	return target, nil
}

const refreshEvery = 2 * time.Second

var errNoneInTmux = errors.New("no agent sessions in tmux")

func pickLines() ([]string, error) {
	all, err := collect()
	if err != nil {
		return nil, err
	}
	lines, ok := view.PickList(all, time.Now(), view.Style{Color: true})
	if !ok {
		return nil, errNoneInTmux
	}
	return lines, nil
}

func pick() error {
	if _, err := exec.LookPath("fzf"); err != nil {
		return fmt.Errorf("fzf not found in PATH")
	}
	lines, err := pickLines()
	if errors.Is(err, errNoneInTmux) {
		return recent()
	}
	if err != nil {
		return err
	}

	dir, err := os.MkdirTemp("", "slarm-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	sock := filepath.Join(dir, "fzf.sock")

	listFile := filepath.Join(dir, "list")
	cmd := exec.Command("fzf", pickArgs(sock, flagAction(selfPath(), listFile))...)
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n"))
	cmd.Stderr = os.Stderr

	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Start(); err != nil {
		return err
	}
	stop := make(chan struct{})
	refreshed := make(chan struct{})
	go func() {
		defer close(refreshed)
		autoRefresh(sock, listFile, stop)
	}()
	err = cmd.Wait()
	close(stop)
	<-refreshed

	if err != nil {
		return fzfError(err)
	}
	paneID, _, _ := strings.Cut(strings.TrimSpace(out.String()), "\t")
	if paneID == switchToRecent {
		return recent()
	}
	markSeen(paneID)
	return tmux.Jump(paneID, os.Getenv("TMUX") != "")
}

const switchToRecent = "recent"

func fzfError(err error) error {
	if exit, ok := err.(*exec.ExitError); ok && (exit.ExitCode() == 1 || exit.ExitCode() == 130) {
		return nil
	}
	return fmt.Errorf("fzf: %w", err)
}

// NOTE: no global --track: it pins the cursor to its row while the query changes, so typing
// would never reach the best match. refreshAction tracks the row only across a reload instead,
// and the load bind drops that tracking once the reload has landed.
func pickArgs(sock, flagAction string) []string {
	return []string{"--ansi", "--layout=reverse",
		"--delimiter=\t", "--with-nth=2..", "--header-lines=1",
		"--id-nth=1", "--listen=" + sock,
		"--bind", "load:untrack-current,change:first",
		"--bind", "ctrl-d:" + flagAction,
		"--bind", "ctrl-r:become(echo " + switchToRecent + ")",
		"--header", "ctrl-d: toggle done · ctrl-r: closed sessions",
		"--preview", "tmux capture-pane -ep -t {1} | grep -v '^\\s*$' | tail -n \"$FZF_PREVIEW_LINES\"",
		"--preview-window", "down,60%,border-top"}
}

func refreshAction(listFile string) string {
	return "track-current+reload-sync(cat " + shellQuote(listFile) + ")+refresh-preview"
}

func flagAction(self, listFile string) string {
	return "execute-silent(" + shellQuote(self) + " done {1})+reload-sync(" +
		shellQuote(self) + " pick-list || cat " + shellQuote(listFile) + ")+refresh-preview"
}

// autoRefresh rebuilds the list every refreshEvery until stop closes and hands it to fzf over
// its --listen socket (fzf has no timer event). The list is built here and fed through a file
// because fzf drops keystrokes while it is reloading, so the reload must be as short as
// possible: reading a small file, not running slarm.
func autoRefresh(sock, listFile string, stop <-chan struct{}) {
	client := &http.Client{
		Timeout: refreshEvery,
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sock)
		}},
	}
	action := refreshAction(listFile)
	var last string
	tick := time.NewTicker(refreshEvery)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return
		case <-tick.C:
		}
		lines, err := pickLines()
		if err != nil {
			continue
		}
		list := strings.Join(lines, "\n")
		if list == last {
			continue
		}
		tmp := listFile + ".tmp"
		if os.WriteFile(tmp, []byte(list), 0o600) != nil || os.Rename(tmp, listFile) != nil {
			continue
		}
		if resp, err := client.Post("http://fzf/", "text/plain", strings.NewReader(action)); err == nil {
			resp.Body.Close()
			last = list
		}
	}
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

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
