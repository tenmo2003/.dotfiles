package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	got, err := closedSessions()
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
	got, err := closedSessions()
	if err != nil || len(got) != 2 {
		t.Fatalf("closedSessions = %+v, %v, want 2 sessions", got, err)
	}
	if age := time.Since(got[0].Since).Round(time.Minute); got[0].ID != "newer" || got[0].LastPrompt != "go on" || age != time.Hour {
		t.Errorf("first = %+v, want newer, ended an hour ago, with its last prompt", got[0])
	}
}
