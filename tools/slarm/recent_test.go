package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"slarm/internal/session"
)

func claudeWithOneLiveAndOneClosed(t *testing.T, pane string) (cwd string) {
	t.Helper()
	cfg, cwd := t.TempDir(), t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	files := map[string]string{
		"sessions/1.json": fmt.Sprintf(`{"pid":%d,"sessionId":"live","tmux":"home:@1.%s"}`, os.Getpid(), pane),
	}
	for _, id := range []string{"live", "closed"} {
		files["projects/p/"+id+".jsonl"] = fmt.Sprintf(`{"type":"user","cwd":%q,"entrypoint":"cli"}`, cwd) +
			"\n" + `{"type":"ai-title","aiTitle":"Fix login"}`
	}
	for name, body := range files {
		path := filepath.Join(cfg, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return cwd
}

func TestClosedSessionsLeavesOutLiveOnes(t *testing.T) {
	cwd := claudeWithOneLiveAndOneClosed(t, "")
	got, err := collectClosed()
	if err != nil || len(got) != 1 || got[0].ID != "closed" || got[0].Cwd != cwd || got[0].Title != "Fix login" {
		t.Errorf("closedSessions = %+v, %v", got, err)
	}
}

func TestResumeCommandQuotesTheID(t *testing.T) {
	if got, want := resumeCommand("a b"), "claude --resume 'a b'"; got != want {
		t.Errorf("resumeCommand = %q, want %q", got, want)
	}
}

func TestPickSwitchesToRecent(t *testing.T) {
	home := testSidebar(t, "100", "home").sessions[0].Pane.ID
	tmuxRun(t, "set-option", "-g", "default-command", "cat")
	bin := t.TempDir()
	// Stands in for fzf: presses ctrl-r where it is bound and escape elsewhere.
	fake := `#!/bin/sh
echo "$*" >> "$FZF_LOG"
word=$(echo "$*" | sed -n 's/.*ctrl-r:become(echo \([a-z]*\)).*/\1/p')
[ -n "$word" ] && echo "$word" || exit 130
`
	if err := os.WriteFile(filepath.Join(bin, "fzf"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	for name, tt := range map[string]struct {
		pane    string
		pickers int
	}{
		"ctrl-r":          {home, 2},
		"nothing in tmux": {"", 1},
	} {
		claudeWithOneLiveAndOneClosed(t, tt.pane)
		log := filepath.Join(t.TempDir(), "log")
		t.Setenv("FZF_LOG", log)
		if err := pick(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		out, _ := os.ReadFile(log)
		runs := strings.Split(strings.TrimSpace(string(out)), "\n")
		if len(runs) != tt.pickers || !strings.Contains(runs[len(runs)-1], "closed Claude sessions") {
			t.Errorf("%s: fzf ran as %q, want %d runs ending in the closed list", name, runs, tt.pickers)
		}
	}
}

// recentSetup makes two closed sessions, "newer" and "older", in the project "app", puts a stub
// fzf first in PATH and attaches a client to a private tmux server. New windows run cat, so the
// command typed into them is shown and never executed.
func recentSetup(t *testing.T, fzf string) (app string) {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not installed")
	}
	cfg, bin, app := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "app")
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TMUX_TMPDIR", t.TempDir())
	t.Setenv("TMUX", "")
	write := func(path, body string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(bin, "fzf"), "#!/bin/sh\n"+fzf+"\n", 0o755)
	if err := os.Mkdir(app, 0o755); err != nil {
		t.Fatal(err)
	}
	for id, age := range map[string]time.Duration{"newer": time.Hour, "older": 2 * time.Hour} {
		path := filepath.Join(cfg, "projects", "p", id+".jsonl")
		write(path, fmt.Sprintf(`{"type":"user","cwd":%q,"entrypoint":"cli"}`, app)+"\n"+
			`{"type":"last-prompt","lastPrompt":"go on"}`, 0o644)
		ended := time.Now().Add(-age)
		if err := os.Chtimes(path, ended, ended); err != nil {
			t.Fatal(err)
		}
	}

	server := tmuxRun(t, "-f", "/dev/null", "new-session", "-d", "-s", "home", "-P", "-F", "#{socket_path},#{pid},0", "sleep 20")
	t.Cleanup(func() { exec.Command("tmux", "kill-server").Run() })
	tmuxRun(t, "set-option", "-g", "default-command", "cat")
	client := exec.Command("tmux", "-C", "attach-session", "-t", "home")
	if _, err := client.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	if err := client.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Process.Kill(); client.Wait() })
	eventually(t, "a client on home", func() bool {
		return tmuxRun(t, "list-clients", "-F", "#{client_session}") == "home"
	})
	t.Setenv("TMUX", server)
	return app
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("never saw %s", what)
}

func TestRecentResumesTheChosenSessionInItsProject(t *testing.T) {
	app := recentSetup(t, `grep "^older"`)
	args := os.Args
	t.Cleanup(func() { os.Args = args })
	os.Args = []string{"slarm", "recent"}
	main()
	eventually(t, "the client on app in "+app, func() bool {
		return tmuxRun(t, "list-clients", "-F", "#{client_session} #{pane_current_path}") == "app "+app
	})
	eventually(t, "the resume command", func() bool {
		return strings.Contains(tmuxRun(t, "capture-pane", "-p", "-t", "=app:"), "claude --resume 'older'")
	})
}

func TestRecentHidesTheIDFromTheList(t *testing.T) {
	recentSetup(t, `case "$*" in *--with-nth=2..*) exit 130;; esac; exit 2`)
	if err := recent(); err != nil {
		t.Errorf("fzf did not get --with-nth=2..: %v", err)
	}
}

func TestRecentQuitsQuietlyWhenNothingIsChosen(t *testing.T) {
	for code, quiet := range map[int]bool{1: true, 130: true, 2: false} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			recentSetup(t, fmt.Sprintf("exit %d", code))
			if err := recent(); (err == nil) != quiet {
				t.Errorf("fzf exit %d gave %v", code, err)
			}
		})
	}
}

func TestRecentReportsThatNothingIsClosed(t *testing.T) {
	recentSetup(t, "exit 130")
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	if err := recent(); err == nil {
		t.Error("recent opened an empty list")
	}
}

func TestClosedSessionsCarryWhatTheListShows(t *testing.T) {
	recentSetup(t, "exit 130")
	got, err := collectClosed()
	if err != nil || len(got) != 2 {
		t.Fatalf("closedSessions = %+v, %v, want 2 sessions", got, err)
	}
	if age := time.Since(got[0].Since).Round(time.Minute); got[0].ID != "newer" || got[0].LastPrompt != "go on" || age != time.Hour {
		t.Errorf("first = %+v, want newer, ended an hour ago, with its last prompt", got[0])
	}
}

func collectClosed() ([]session.Session, error) {
	closed, err := closedSessions()
	if err != nil {
		return nil, err
	}
	return slices.Collect(closed), nil
}

func TestChooseClosedStopsLoadingOnceFzfIsGone(t *testing.T) {
	for name, tt := range map[string]struct {
		fzf    string
		chosen bool
	}{
		"picked the first row": {"head -n 1", true},
		"escaped":              {"head -n 1 >/dev/null; exit 130", false},
	} {
		t.Run(name, func(t *testing.T) {
			recentSetup(t, tt.fzf)
			deadline := time.Now().Add(5 * time.Second)
			endless := func(yield func(session.Session) bool) {
				for i := 0; time.Now().Before(deadline); i++ {
					if !yield(session.Session{ID: fmt.Sprint(i), Title: "Fix login"}) {
						return
					}
				}
				t.Error("still loading after fzf exited")
			}
			got, ok, err := chooseClosed(endless)
			if err != nil || ok != tt.chosen || (ok && got.ID != "0") {
				t.Errorf("chooseClosed = %+v, %v, %v", got, ok, err)
			}
		})
	}
}

func TestChooseClosedKeepsTheNewestOfTwoCopies(t *testing.T) {
	recentSetup(t, `rows=$(cat); [ "$(echo "$rows" | wc -l)" = 1 ] && echo "$rows"`)
	copies := []session.Session{{ID: "a", Title: "T", Cwd: "/newer"}, {ID: "a", Title: "T", Cwd: "/older"}}
	got, ok, err := chooseClosed(slices.Values(copies))
	if err != nil || !ok || got.Cwd != "/newer" {
		t.Errorf("chooseClosed = %+v, %v, %v, want the only row to be the newer copy", got, ok, err)
	}
}

func TestChooseClosedReturnsOnceFzfIsGoneEvenWithoutMoreRows(t *testing.T) {
	recentSetup(t, "head -n 1")
	oneThenSlow := func(yield func(session.Session) bool) {
		if yield(session.Session{ID: "a", Title: "T"}) {
			time.Sleep(3 * time.Second)
		}
	}
	start := time.Now()
	got, ok, err := chooseClosed(oneThenSlow)
	if err != nil || !ok || got.ID != "a" {
		t.Errorf("chooseClosed = %+v, %v, %v", got, ok, err)
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("chooseClosed returned %v after fzf had exited", took)
	}
}

func TestClosedSessionsReadsNoFurtherThanTheCaller(t *testing.T) {
	recentSetup(t, "exit 130")
	closed, err := closedSessions()
	if err != nil {
		t.Fatal(err)
	}
	for s := range closed {
		if s.ID != "newer" {
			t.Errorf("first = %q, want newer", s.ID)
		}
		break
	}

	older := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects", "p", "older.jsonl")
	var ids []string
	for s := range closed {
		ids = append(ids, s.ID)
		if err := os.RemoveAll(older); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(ids, []string{"newer"}) {
		t.Errorf("closedSessions = %v, want only newer: older was removed before it was reached", ids)
	}
}

func TestChooseClosedDoesNotOpenFzfWhenNothingIsClosed(t *testing.T) {
	opened := filepath.Join(t.TempDir(), "opened")
	recentSetup(t, "touch "+shellQuote(opened)+"; exit 130")
	isOpen := func() bool { _, err := os.Stat(opened); return err == nil }
	none := func(func(session.Session) bool) {
		for range 25 {
			if isOpen() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	_, ok, err := chooseClosed(none)
	if ok || err == nil || err.Error() != "no closed Claude sessions to resume" {
		t.Errorf("chooseClosed = %v, %v, want it to say that nothing is closed", ok, err)
	}
	if isOpen() {
		t.Error("fzf opened with nothing to list")
	}
}

func TestChooseClosedRejectsARowItDidNotList(t *testing.T) {
	recentSetup(t, "cat >/dev/null; echo unknown")
	got, ok, err := chooseClosed(slices.Values([]session.Session{{ID: "a", Title: "T"}}))
	if ok || err == nil {
		t.Errorf("chooseClosed = %+v, %v, %v, want an error", got, ok, err)
	}
}

func TestChooseClosedColoursTheRows(t *testing.T) {
	recentSetup(t, `grep "$(printf '\033')"`)
	got, ok, err := chooseClosed(slices.Values([]session.Session{{ID: "a", Title: "T"}}))
	if err != nil || !ok || got.ID != "a" {
		t.Errorf("chooseClosed = %+v, %v, %v, want a coloured row for a", got, ok, err)
	}
}
