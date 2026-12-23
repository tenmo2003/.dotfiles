package main

import (
	"cmp"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"slarm/internal/panel"
	"slarm/internal/seen"
	"slarm/internal/session"
	"slarm/internal/term"
	"slarm/internal/tmux"
	"slarm/internal/view"
)

func openPanel(args []string) error {
	fs := flag.NewFlagSet("slarm panel", flag.ExitOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	name := fs.String("layout", "", "grid, cols, rows or main")
	fs.Parse(args)
	if fs.NArg() > 0 {
		return fmt.Errorf("panel: unexpected argument %q", fs.Arg(0))
	}
	if *name != "" {
		if _, err := panel.ParseLayout(*name); err != nil {
			return err
		}
	}

	unlock := seen.Lock(panelStatePath())
	defer unlock()
	insideTmux := os.Getenv("TMUX") != ""
	sidebar, err := tmux.FindSidebar()
	if err != nil {
		return err
	}
	if sidebar != "" {
		if *name != "" {
			if err := tmux.SendKey(sidebar, layoutKeys(panel.Layout(*name))); err != nil {
				return err
			}
		}
		return tmux.Jump(sidebar, insideTmux)
	}

	if err := tmux.ReturnAll(); err != nil {
		return fmt.Errorf("returning panes of an earlier panel: %w", err)
	}
	sidebar, err = tmux.OpenPanel(shellQuote(selfPath())+" panel-sidebar "+shellQuote(*name), sidebarEnv()...)
	if err != nil {
		return err
	}
	if err := tmux.SetupPanel(sidebar); err != nil {
		return err
	}
	unlock()
	return tmux.Jump(sidebar, insideTmux)
}

// tmux starts the sidebar with its own environment, not the caller's.
func sidebarEnv() []string {
	var env []string
	for _, name := range []string{"SLARM_ICONS", "SSH_CONNECTION"} {
		if v := os.Getenv(name); v != "" {
			env = append(env, name+"="+v)
		}
	}
	return env
}

func panelStatePath() string {
	return filepath.Join(filepath.Dir(seen.DefaultPath()), "panel.json")
}

func selfPath() string {
	if self, err := os.Executable(); err == nil {
		return self
	}
	return "slarm"
}

func layoutNames() []string {
	names := make([]string, len(panel.Layouts))
	for i, l := range panel.Layouts {
		names[i] = string(l)
	}
	return names
}

// layoutKeys starts with Esc to leave the filter or the help, which would take the key.
func layoutKeys(l panel.Layout) string {
	return string(rune(escape)) + layoutKey(l)
}

func layoutKey(l panel.Layout) string {
	return fmt.Sprint(slices.Index(panel.Layouts, l) + 1)
}

type arrangement struct {
	layout        panel.Layout
	width, height int
	sidebar       int
	tiles         string
}

type sidebar struct {
	pane      string
	statePath string
	state     panel.State
	saved     panel.State
	unshown   []string

	sessions []session.Session
	window   tmux.PanelWindow
	applied  arrangement
	titles   map[string]string

	listed  []session.Session
	rows    []session.Session
	cursor  int
	owner   []int
	list    view.Sidebar
	message string

	filter string
	typing bool
	help   bool
}

func runSidebar(layout string) error {
	pane := os.Getenv("TMUX_PANE")
	if pane == "" {
		return fmt.Errorf("panel-sidebar must run in a tmux pane")
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGWINCH)
	restore, err := term.MakeRaw(os.Stdin.Fd())
	if err != nil {
		return err
	}
	defer restore()
	fmt.Print(view.EnterScreen + view.MouseOn)
	defer fmt.Print(view.MouseOff + view.LeaveScreen)

	s := &sidebar{pane: pane, statePath: panelStatePath()}
	s.state = panel.LoadState(s.statePath)
	if l, err := panel.ParseLayout(layout); err == nil {
		s.state.Layout = l
	}
	s.reload()
	s.showSelected()
	s.sync()

	events := make(chan []term.Event)
	go readInput(term.Events, events)
	tick := time.NewTicker(refreshEvery)
	defer tick.Stop()
	for {
		s.draw()
		select {
		case sig := <-signals:
			if sig != syscall.SIGWINCH {
				return s.close()
			}
			s.sync()
		case <-tick.C:
			s.reload()
			s.sync()
		case es := <-events:
			for _, e := range es {
				if s.handle(e) {
					err := s.close()
					if err == nil {
						return nil
					}
					s.message = err.Error()
				}
				if e.Char != 0 || e.Key == term.Click {
					s.sync()
				}
			}
		}
	}
}

func (s *sidebar) reload() {
	all, err := collect()
	if err != nil {
		s.fail(err)
		return
	}
	s.sessions = all
}

func (s *sidebar) fail(err error) {
	if err != nil {
		s.message = err.Error()
	}
}

func (s *sidebar) showSelected() {
	for _, id := range s.state.Selected {
		for _, ss := range s.sessions {
			if ss.ID == id && ss.Pane.InTmux() && !s.show(ss.Pane.ID) {
				s.unshown = append(s.unshown, id)
			}
		}
	}
}

func (s *sidebar) sync() {
	w, err := tmux.Panel(s.pane)
	if err != nil {
		s.fail(err)
		return
	}
	s.window = w
	ids := tileIDs(w)
	now := arrangement{s.state.Layout, w.Width, w.Height, s.applied.sidebar, strings.Join(ids, ",")}
	switch {
	case len(ids) == 0:
		s.applied = now
	case now != s.applied:
		s.arrange(ids)
	case !w.Zoomed && s.applied.sidebar != 0 && w.Sidebar != s.applied.sidebar:
		s.state.Sidebar, s.applied.sidebar = w.Sidebar, w.Sidebar
	}
	maps.DeleteFunc(s.titles, func(id, _ string) bool { return !slices.Contains(ids, id) })
	for _, id := range ids {
		if s.titleOf(id) != s.titles[id] {
			s.setTitle(id)
		}
	}
	s.rebuildRows()
	s.save()
}

func (s *sidebar) titleOf(pane string) string {
	var latest *session.Session
	for i, ss := range s.sessions {
		if ss.Pane.ID == pane && (latest == nil || ss.Since.After(latest.Since)) {
			latest = &s.sessions[i]
		}
	}
	if latest == nil {
		return ""
	}
	return view.PanelTitle(*latest)
}

func (s *sidebar) setTitle(pane string) {
	title := s.titleOf(pane)
	if err := tmux.SetTitle(pane, title); err != nil {
		s.fail(err)
		return
	}
	if s.titles == nil {
		s.titles = map[string]string{}
	}
	s.titles[pane] = title
}

func tileIDs(w tmux.PanelWindow) []string {
	ids := make([]string, len(w.Tiles))
	for i, t := range w.Tiles {
		ids[i] = t.ID
	}
	return ids
}

func (s *sidebar) plan(w tmux.PanelWindow, ids []string) (layout string, a arrangement, ok bool) {
	layout, ok = panel.Arrange(s.state.Layout, w.Width, w.Height, s.state.Sidebar, len(ids))
	a = arrangement{s.state.Layout, w.Width, w.Height, 0, strings.Join(ids, ",")}
	if ok {
		a.sidebar = panel.ClampSidebar(s.state.Sidebar, w.Width)
	}
	return layout, a, ok
}

func (s *sidebar) arrange(ids []string) {
	layout, next, ok := s.plan(s.window, ids)
	if !ok {
		s.message = "window too small for this layout"
	} else if err := tmux.SelectLayout(s.pane, layout); err != nil {
		s.fail(err)
		next.sidebar = 0
	}
	s.applied = next
}

func (s *sidebar) rebuildRows() {
	var current session.Session
	if s.cursor < len(s.rows) {
		current = s.rows[s.cursor]
	}
	s.rows = slices.DeleteFunc(session.ByAttention(withBareTiles(s.sessions, s.window.Tiles, tmux.Panes)),
		func(r session.Session) bool {
			_, shown := s.tile(r.Pane.ID)
			return !shown && !r.Pickable()
		})
	s.listed = s.rows
	// NOTE: letters outside ASCII arrive one byte at a time; an unfinished one must not match yet.
	filter := strings.ToValidUTF8(s.filter, "")
	s.rows = slices.DeleteFunc(slices.Clone(s.listed), func(r session.Session) bool { return !r.Matches(filter) })
	same := slices.IndexFunc(s.rows, func(r session.Session) bool {
		return r.PID == current.PID && r.Pane.ID == current.Pane.ID
	})
	if same >= 0 {
		s.cursor = same
	}
	s.cursor = max(min(s.cursor, len(s.rows)-1), 0)
}

func withBareTiles(all []session.Session, tiles []tmux.Tile, panes func() map[string]session.Pane) []session.Session {
	out := slices.Clone(all)
	for _, t := range tiles {
		if slices.ContainsFunc(all, func(s session.Session) bool { return s.Pane.ID == t.ID }) {
			continue
		}
		p, ok := panes()[t.ID]
		if !ok {
			continue
		}
		out = append(out, session.Session{Pane: p, Title: "(no agent here)"})
	}
	return out
}

func (s *sidebar) save() {
	shown := selection(s.sessions, s.window.Tiles)
	s.unshown = slices.DeleteFunc(s.unshown, func(id string) bool { return slices.Contains(shown, id) })
	s.state.Selected = append(shown, s.unshown...)
	if reflect.DeepEqual(s.state, s.saved) {
		return
	}
	if err := s.state.Save(s.statePath); err != nil {
		s.fail(err)
		return
	}
	s.saved = s.state
}

func selection(all []session.Session, tiles []tmux.Tile) []string {
	ids := []string{}
	for _, t := range tiles {
		for _, s := range all {
			if t.Borrowed && s.Pane.ID == t.ID {
				ids = append(ids, s.ID)
			}
		}
	}
	return ids
}

func (s *sidebar) close() error { return tmux.ReturnAll() }

func (s *sidebar) draw() {
	st := view.Style{Color: os.Getenv("NO_COLOR") == ""}
	var height int
	st.Width, height = termSize()
	shown := map[string]bool{}
	for _, t := range s.window.Tiles {
		shown[t.ID] = true
	}
	var lines []string
	lines, s.owner = s.list.Render(view.SidebarContent{Sessions: s.rows, Shown: shown, Cursor: s.cursor,
		Layouts: layoutNames(), Layout: string(s.state.Layout), Message: s.message, Height: height,
		Listed: s.listed, Filter: s.filter, Typing: s.typing, Help: s.help}, time.Now(), st)
	os.Stdout.WriteString(view.Frame(lines, height))
}

func (s *sidebar) handle(e term.Event) (quit bool) {
	s.message = ""
	if s.help {
		s.help = e.Key == term.WheelUp || e.Key == term.WheelDown
		return false
	}
	if s.typing && e.Char != 0 {
		s.typeFilter(e.Char)
		return false
	}
	switch e.Key {
	case term.Up, term.WheelUp:
		s.move(-1)
	case term.Down, term.WheelDown:
		s.move(1)
	case term.Top:
		s.move(-len(s.rows))
	case term.Bottom:
		s.move(len(s.rows))
	case term.Click:
		if i := e.Row - 1; i >= 0 && i < len(s.owner) && s.owner[i] != view.NoRow {
			s.cursor = s.owner[i]
			s.toggle()
		}
	}
	switch e.Char {
	case 'k':
		s.move(-1)
	case 'j':
		s.move(1)
	case 'g':
		s.move(-len(s.rows))
	case 'G':
		s.move(len(s.rows))
	case ' ':
		s.toggle()
	case '\r':
		s.focus()
	case 'z':
		s.goHome()
	case 'o':
		s.only()
	case 'm':
		s.promote()
	case 'd':
		s.toggleDone()
	case 'n':
		s.nextAttention(1)
	case 'N':
		s.nextAttention(-1)
	case '/':
		s.setFilter("")
		s.typing = true
	case escape:
		s.setFilter("")
	case '?':
		s.help = true
	case '\t':
		s.state.Layout = s.state.Layout.Next()
	case '1', '2', '3', '4':
		s.state.Layout = panel.Layouts[e.Char-'1']
	case '<':
		s.resize(-4)
	case '>':
		s.resize(4)
	case 'q', ctrlC:
		return true
	}
	return false
}

const (
	ctrlC     = 0x03
	ctrlH     = 0x08
	ctrlU     = 0x15
	escape    = 0x1b
	backspace = 0x7f
)

func (s *sidebar) typeFilter(char byte) {
	switch {
	case char == '\r':
		s.typing = false
	case char == escape || char == ctrlC:
		s.typing = false
		s.setFilter("")
	case char == ctrlU:
		s.setFilter("")
	case char == backspace || char == ctrlH:
		_, size := utf8.DecodeLastRuneInString(s.filter)
		s.typing = s.filter != ""
		s.setFilter(s.filter[:len(s.filter)-size])
	case char >= ' ':
		s.setFilter(s.filter + string([]byte{char}))
	}
}

func (s *sidebar) setFilter(filter string) {
	if filter == s.filter {
		return
	}
	before, _ := s.current()
	s.filter = filter
	s.rebuildRows()
	if now, _ := s.current(); now != before {
		s.cursor = 0
	}
}

func (s *sidebar) nextAttention(step int) {
	for i := 1; i <= len(s.rows); i++ {
		at := (s.cursor + i*step + i*len(s.rows)) % len(s.rows)
		if s.rows[at].NeedsAttention() {
			s.cursor = at
			return
		}
	}
	s.message = "nothing is waiting or done"
}

func (s *sidebar) toggleDone() {
	pane, ok := s.current()
	if !ok {
		return
	}
	if err := flagDone(pane); err != nil {
		s.fail(err)
		return
	}
	s.reload()
}

func (s *sidebar) move(delta int) {
	s.cursor = max(min(s.cursor+delta, len(s.rows)-1), 0)
}

func (s *sidebar) resize(delta int) {
	s.state.Sidebar = panel.ClampSidebar(s.state.Sidebar+delta, s.window.Width)
	s.applied = arrangement{}
}

func (s *sidebar) current() (pane string, ok bool) {
	if s.cursor >= len(s.rows) {
		return "", false
	}
	return s.rows[s.cursor].Pane.ID, true
}

func (s *sidebar) tile(pane string) (tmux.Tile, bool) {
	i := slices.IndexFunc(s.window.Tiles, func(t tmux.Tile) bool { return t.ID == pane })
	if i < 0 {
		return tmux.Tile{}, false
	}
	return s.window.Tiles[i], true
}

const (
	noOtherWindow = "opened in this panel, it has no other window"
	noRoom        = "no room for another tile in this layout"
)

func (s *sidebar) toggle() {
	pane, ok := s.current()
	if !ok {
		return
	}
	t, shown := s.tile(pane)
	switch {
	case !shown:
		s.show(pane)
	case !t.Borrowed:
		s.message = noOtherWindow
	default:
		s.hide(pane)
	}
}

func slotCommand(pane string) string {
	return shellQuote(selfPath()) + " panel-slot " + shellQuote(pane)
}

func (s *sidebar) show(pane string) bool {
	w, err := tmux.Panel(s.pane)
	if err != nil {
		s.fail(err)
		return false
	}
	layout, next, ok := s.plan(w, append(tileIDs(w), pane))
	if !ok {
		s.message = noRoom
		return false
	}
	s.setTitle(pane)
	if err := tmux.Borrow(pane, slotCommand(pane), tmux.Arrangement{Sidebar: s.pane, Layout: layout}); err != nil {
		s.fail(err)
		return false
	}
	s.applied = next
	return true
}

func (s *sidebar) hide(pane string) bool {
	left := slices.DeleteFunc(tileIDs(s.window), func(id string) bool { return id == pane })
	layout, next, ok := s.plan(s.window, left)
	if err := tmux.Return(pane, tmux.Arrangement{Sidebar: s.pane, Layout: layout}); err != nil {
		s.fail(err)
		return false
	}
	if ok {
		s.applied = next
	}
	return true
}

func (s *sidebar) focus() {
	pane, ok := s.current()
	if !ok {
		return
	}
	if _, shown := s.tile(pane); !shown {
		if !s.show(pane) {
			return
		}
		s.sync()
	}
	s.fail(tmux.Focus(pane))
}

func (s *sidebar) goHome() {
	pane, ok := s.current()
	if !ok {
		return
	}
	if t, shown := s.tile(pane); shown {
		if !t.Borrowed {
			s.message = noOtherWindow
			return
		}
		if !s.hide(pane) {
			return
		}
	}
	s.fail(tmux.Jump(pane, true))
}

func (s *sidebar) only() {
	pane, ok := s.current()
	if !ok {
		return
	}
	w, err := tmux.Panel(s.pane)
	if err != nil {
		s.fail(err)
		return
	}
	s.window = w
	_, shown := s.tile(pane)
	var kept, away []string
	if !shown {
		kept = append(kept, pane)
	}
	for _, t := range s.window.Tiles {
		if t.Borrowed && t.ID != pane {
			away = append(away, t.ID)
		} else {
			kept = append(kept, t.ID)
		}
	}
	layout, next, ok := s.plan(s.window, kept)
	if !ok {
		s.message = noRoom
		return
	}
	arranged := tmux.Arrangement{Sidebar: s.pane, Layout: layout}
	if shown {
		err = tmux.ReturnTogether(away, arranged)
	} else {
		s.setTitle(pane)
		err = tmux.BorrowInstead(away, pane, slotCommand(pane), arranged)
	}
	if err != nil {
		s.fail(err)
		return
	}
	s.applied = next
	s.unshown = nil
	s.message = ""
	if len(kept) > 1 {
		s.message = "a pane opened in this panel stays"
	}
}

func (s *sidebar) promote() {
	pane, ok := s.current()
	if !ok {
		return
	}
	if _, shown := s.tile(pane); !shown {
		s.message = "show it first (space)"
		return
	}
	if first := s.window.Tiles[0].ID; first != pane {
		s.fail(tmux.SwapTiles(pane, first))
	}
}

func runSlot(pane string) error {
	self := os.Getenv("TMUX_PANE")
	restore, err := term.MakeRaw(os.Stdin.Fd())
	if err != nil {
		return err
	}
	defer restore()
	fmt.Print(view.EnterScreen)
	defer fmt.Print(view.LeaveScreen)

	events := make(chan []term.Event)
	go readInput(term.Events, events)
	resized := make(chan os.Signal, 1)
	signal.Notify(resized, syscall.SIGWINCH)
	tick := time.NewTicker(refreshEvery)
	defer tick.Stop()

	message := "This session is open in the slarm panel."
	for {
		_, height := termSize()
		os.Stdout.WriteString(view.Frame([]string{"", " " + message, " Press Enter to bring it back here."}, cmp.Or(height, 24)))
		select {
		case <-resized:
		case <-tick.C:
			if held, err := tmux.HoldsSlot(self, pane); err == nil && !held {
				return nil
			}
		case es := <-events:
			if !slices.Contains(es, term.Event{Char: '\r'}) {
				continue
			}
			if err := tmux.Return(pane, tmux.Arrangement{}); err != nil {
				message = err.Error()
			}
		}
	}
}
