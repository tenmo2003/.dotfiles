package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"slarm/internal/agent"
	"slarm/internal/proc"
	"slarm/internal/seen"
	"slarm/internal/session"
)

func startFakeAgent(t *testing.T, name string, args ...string) (run func(line string) string) {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command("go", "build", "-o", filepath.Join(dir, "slarm"), ".").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	script := filepath.Join(dir, name)
	body := "#!/bin/sh\nwhile read -r line; do sh -c \"$line; echo exit \\$?\" 2>&1; echo END; done\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(script, args...)
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Close(); cmd.Wait() })
	return func(line string) string {
		t.Helper()
		fmt.Fprintln(in, line)
		var got strings.Builder
		buf := make([]byte, 4096)
		for !strings.HasSuffix(got.String(), "END\n") {
			n, err := out.Read(buf)
			if err != nil {
				t.Fatalf("%s: %v after %q", line, err, got.String())
			}
			got.Write(buf[:n])
		}
		return strings.TrimSuffix(got.String(), "END\n")
	}
}

func codexHook(event, extra string) string {
	return fmt.Sprintf(`printf %%s '{"hook_event_name":"%s","session_id":"s1","cwd":"/p"%s}' | slarm hook codex`, event, extra)
}

func TestCodexHooksPutTheSessionInItsPane(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("TMUX_PANE", "%7")
	run := startFakeAgent(t, "codex")
	panes := map[string]session.Pane{"%7": {ID: "%7", Session: "work"}}

	for _, step := range []struct {
		event, extra string
		want         session.State
	}{
		{"SessionStart", `,"source":"startup"`, session.Idle},
		{"UserPromptSubmit", `,"prompt":"fix the login"`, session.Running},
		{"PermissionRequest", "", session.Waiting},
		{"PostToolUse", "", session.Running},
		{"Stop", "", session.Idle},
	} {
		if out := run(codexHook(step.event, step.extra)); out != "exit 0\n" {
			t.Fatalf("%s printed %q, but Codex reads what its hooks print", step.event, out)
		}
		got := reportedSessions(panes)
		if len(got) != 1 || got[0].State != step.want || got[0].Pane.Session != "work" || got[0].Agent != "codex" {
			t.Fatalf("after %s: %+v, want %s", step.event, got, step.want)
		}
	}
	if s := reportedSessions(panes)[0]; s.Title != "fix the login" || !s.Pickable() {
		t.Errorf("session = %+v", s)
	}
	run(codexHook("SessionEnd", ""))
	if got := reportedSessions(panes); len(got) != 0 {
		t.Errorf("after SessionEnd: %+v", got)
	}
}

func TestCodexExecIsNotListed(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	run := startFakeAgent(t, "codex", "exec", "fix")
	if out := run(codexHook("UserPromptSubmit", "")); out != "exit 0\n" {
		t.Errorf("hook printed %q", out)
	}
	if got := reportedSessions(nil); len(got) != 0 {
		t.Errorf("listed %+v", got)
	}
}

// NOTE: Codex takes exit code 2 from a Stop hook as an order to keep working.
func TestAFailingHookNeverExitsWithTwo(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	run := startFakeAgent(t, "codex")
	for line, why := range map[string]string{
		"echo nope | slarm hook codex":                "reading the hook input",
		"slarm hook":                                  "usage",
		"slarm hook other":                            "usage",
		"slarm hook codex extra":                      "usage",
		"slarm report -nope":                          "not defined",
		"slarm report -agent codex -state busy":       "unknown state",
		"slarm report -agent codex -state idle extra": "unexpected argument",
		"slarm report -agent ../x -state idle":        "needs a program name",
		"slarm report -agent claude -state idle":      "without reports",
		"slarm report -agent missing -state idle":     "not started by missing",
	} {
		if out := run(line); !strings.HasSuffix(out, "exit 1\n") || !strings.Contains(out, why) {
			t.Errorf("%s: %q, want exit 1 and %q", line, out, why)
		}
	}
	if got := agent.LoadLive(agentsDir(), proc.Start); len(got) != 0 {
		t.Errorf("a failing report was saved: %+v", got)
	}
}

func TestAnyAgentCanReport(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	run := startFakeAgent(t, "omp")
	if out := run("slarm report -agent omp -state waiting -session x -prompt hello"); out != "exit 0\n" {
		t.Fatal(out)
	}
	got := reportedSessions(nil)
	if len(got) != 1 || got[0].Agent != "omp" || got[0].ID != "x" || got[0].State != session.Waiting || got[0].LastPrompt != "hello" {
		t.Errorf("sessions = %+v", got)
	}
	if cwd, _ := os.Getwd(); got[0].Cwd != cwd || got[0].PID == 0 {
		t.Errorf("session = %+v, want it in %s", got[0], cwd)
	}
	run("slarm report -agent omp -state running -prompt again")
	if s := reportedSessions(nil)[0]; s.Title != "hello" || s.LastPrompt != "again" {
		t.Errorf("session = %+v", s)
	}
	run("slarm report -agent omp -state ended")
	if got := reportedSessions(nil); len(got) != 0 {
		t.Errorf("after ended: %+v", got)
	}
}

func TestCollectListsReportedSessionsAsUnreadWhenDone(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Setenv("TMUX_PANE", "")
	run := startFakeAgent(t, "codex")
	run(codexHook("UserPromptSubmit", `,"prompt":"hi"`))
	if all, err := collect(); err != nil || len(all) != 1 || all[0].Unread {
		t.Fatalf("collect() = %+v, %v", all, err)
	}
	run("sleep 0.01")
	run(codexHook("Stop", ""))
	for range 2 {
		if all, err := collect(); err != nil || len(all) != 1 || !all[0].Unread {
			t.Fatalf("collect() = %+v, %v, want one done session", all, err)
		}
	}
	store, _ := seen.Load(seen.DefaultPath())
	store.Mark("s1", time.Now())
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if all, err := collect(); err != nil || len(all) != 1 || all[0].Unread {
			t.Fatalf("collect() = %+v, %v, want it to stay seen", all, err)
		}
	}
}

func TestAHookScriptNamedAfterTheAgentIsNotTheAgent(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	run := startFakeAgent(t, "omp")
	script := filepath.Join(t.TempDir(), "omp.sh")
	if err := os.WriteFile(script, []byte("slarm report -agent omp -state waiting\ntrue\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := run("sh " + script); out != "exit 0\n" {
		t.Fatal(out)
	}
	if got := reportedSessions(nil); len(got) != 1 {
		t.Errorf("sessions = %+v, want the one of omp", got)
	}
}

func TestAResumedCodexSessionCanBePickedBeforeItsNextPrompt(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("TMUX_PANE", "%7")
	run := startFakeAgent(t, "codex")
	panes := map[string]session.Pane{"%7": {ID: "%7"}}
	run(codexHook("SessionStart", `,"source":"startup"`))
	if s := reportedSessions(panes)[0]; s.Pickable() {
		t.Errorf("an unused session is listed: %+v", s)
	}
	run(codexHook("SessionStart", `,"source":"resume"`))
	if s := reportedSessions(panes)[0]; !s.Pickable() || s.Title == "" {
		t.Errorf("the resumed session is hidden: %+v", s)
	}
	run(codexHook("UserPromptSubmit", `,"prompt":"go on"`))
	if s := reportedSessions(panes)[0]; s.Title != "go on" {
		t.Errorf("Title = %q", s.Title)
	}
}

func TestTheCodexDaemonExplainsItself(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	run := startFakeAgent(t, "codex", "app-server", "--listen", "unix://")
	if out := run(codexHook("UserPromptSubmit", `,"prompt":"hi"`)); !strings.HasPrefix(out, `{"systemMessage":"slarm `) || !strings.HasSuffix(out, "daemon stop\"}\nexit 0\n") {
		t.Errorf("hook printed %q", out)
	}
	if out := run(codexHook("PreToolUse", "")); out != "exit 0\n" {
		t.Errorf("hook printed %q", out)
	}
	if got := reportedSessions(nil); len(got) != 0 {
		t.Errorf("listed %+v", got)
	}
}

func TestQwenHooksAreUnderstood(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	run := startFakeAgent(t, "qwen")
	if out := run(strings.Replace(codexHook("PermissionRequest", ""), "hook codex", "hook qwen", 1)); out != "exit 0\n" {
		t.Fatal(out)
	}
	if got := reportedSessions(nil); len(got) != 1 || got[0].Agent != "qwen" || got[0].State != session.Waiting {
		t.Errorf("sessions = %+v", got)
	}
}

func TestAPluginMayReportForItsOwnProcess(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	report := func(pid int) error {
		return runReport([]string{"-agent", "omp", "-pid", strconv.Itoa(pid), "-state", "idle", "-title", "Login fix", "-cwd", "/p"})
	}
	if err := report(os.Getpid()); err != nil {
		t.Fatal(err)
	}
	if got := reportedSessions(nil); len(got) != 1 || got[0].PID != os.Getpid() || got[0].Title != "Login fix" || got[0].Cwd != "/p" {
		t.Errorf("sessions = %+v", got)
	}
	if err := report(1 << 30); err == nil {
		t.Error("a missing process was accepted")
	}
}

func TestPluginsArePrinted(t *testing.T) {
	for _, name := range []string{"omp", "opencode"} {
		var out strings.Builder
		if err := printPlugin([]string{name}, &out); err != nil || !strings.Contains(out.String(), `"-agent", "`+name+`"`) {
			t.Errorf("plugin %s: %v\n%s", name, err, out.String())
		}
	}
	if err := printPlugin([]string{"codex"}, io.Discard); err == nil {
		t.Error("codex has a plugin")
	}
}

func TestAnAppServerForAnotherProgramStaysQuiet(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	run := startFakeAgent(t, "codex", "app-server")
	if out := run(codexHook("UserPromptSubmit", `,"prompt":"hi"`)); out != "exit 0\n" {
		t.Errorf("hook printed %q", out)
	}
	if got := reportedSessions(nil); len(got) != 0 {
		t.Errorf("listed %+v", got)
	}
}

func TestUsageSaysWhereEachPluginIsSaved(t *testing.T) {
	for _, name := range []string{"omp", "opencode"} {
		var out strings.Builder
		if err := printPlugin([]string{name}, &out); err != nil {
			t.Fatal(err)
		}
		_, rest, _ := strings.Cut(out.String(), "slarm plugin "+name+" > ")
		path, _, ok := strings.Cut(rest, "\n")
		if !ok || !strings.Contains(usage, path) {
			t.Errorf("the usage does not name %q, where the %s plugin says it goes", path, name)
		}
	}
}
