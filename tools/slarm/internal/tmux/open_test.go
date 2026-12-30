package tmux

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOpenInProjectReusesTheProjectSession(t *testing.T) {
	privateTmux(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// A session whose name only starts with the project's must not be taken for it.
	if _, err := run("-f", "/dev/null", "new-session", "-d", "-s", "my_app-server"); err != nil {
		t.Fatal(err)
	}

	dir := filepath.Join(root, "my.app")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i, file := range []string{"first", "second"} {
		pane, err := OpenInProject(dir, "touch '"+file+"'")
		if err != nil {
			t.Fatal(err)
		}
		if got := Panes()[pane]; got.Session != "my_app" || got.WindowIdx != i {
			t.Errorf("%s opened in %s:%d, want my_app:%d", file, got.Session, got.WindowIdx, i)
		}
		waitForFile(t, filepath.Join(dir, file))
	}
}

func waitForFile(t *testing.T, path string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(path); err == nil {
			return
		}
	}
	t.Fatalf("%s was never created: the command did not run in the project directory", path)
}

func privateTmux(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not installed")
	}
	t.Setenv("TMUX_TMPDIR", t.TempDir())
	t.Setenv("TMUX", "")
	t.Setenv("SHELL", "/bin/sh")
	t.Cleanup(func() { run("kill-server") })
}

func TestProjectSessionReplacesWhatTmuxReserves(t *testing.T) {
	if got, want := ProjectSession("/p/my.app:v2"), "my_app_v2"; got != want {
		t.Errorf("ProjectSession = %q, want %q", got, want)
	}
}

func TestOpenInProjectTakesTheDirectoryLiterally(t *testing.T) {
	privateTmux(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := run("-f", "/dev/null", "new-session", "-d", "-s", "other"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"C#Sharp", "x#{pid}"} {
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for i, file := range []string{"first", "second"} {
			pane, err := OpenInProject(dir, "touch "+file)
			if err != nil {
				t.Fatal(err)
			}
			if got := Panes()[pane]; got.Session != name || got.WindowIdx != i {
				t.Errorf("opened in %s:%d, want %s:%d", got.Session, got.WindowIdx, name, i)
			}
			waitForFile(t, filepath.Join(dir, file))
		}
	}
}

func TestOpenInProjectIgnoresAWindowNamedLikeTheProject(t *testing.T) {
	privateTmux(t)
	dir := filepath.Join(t.TempDir(), "=app")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := run("-f", "/dev/null", "new-session", "-d", "-s", "=app"); err != nil {
		t.Fatal(err)
	}
	current, err := run("new-session", "-d", "-s", "other", "-n", "=app", "-P", "-F", "#{socket_path},#{pid},#{session_id}")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMUX", strings.Replace(current, "$", "", 1))
	pane, err := OpenInProject(dir, "true")
	if err != nil {
		t.Fatal(err)
	}
	if got := Panes()[pane]; got.Session != "=app" || got.WindowIdx != 1 {
		t.Errorf("opened in %s:%d, want =app:1", got.Session, got.WindowIdx)
	}
}
