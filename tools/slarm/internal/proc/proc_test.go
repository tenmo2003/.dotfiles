package proc

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestStartOfSelf(t *testing.T) {
	if got := Start(os.Getpid()); got == "" {
		t.Error("Start(self) is empty")
	}
	if got := Start(-1); got != "" {
		t.Errorf("Start(-1) = %q, want empty", got)
	}
}

func TestParentAndArgsOfSelf(t *testing.T) {
	if got := Parent(os.Getpid()); got != os.Getppid() {
		t.Errorf("Parent(self) = %d, want %d", got, os.Getppid())
	}
	if got := Args(os.Getpid()); !slices.Equal(got, os.Args) {
		t.Errorf("Args(self) = %q, want %q", got, os.Args)
	}
	if got := Args(-1); got != nil {
		t.Errorf("Args(-1) = %q, want nil", got)
	}
}

func TestStatOfAProcessNamedLikeStatItself(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a) 1 (b")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nread -r _\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(path)
	in, _ := cmd.StdinPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { in.Close(); cmd.Wait() }()
	if got := Parent(cmd.Process.Pid); got != os.Getpid() {
		t.Errorf("Parent = %d, want %d", got, os.Getpid())
	}
}

func TestAncestorIsMissingForAnUnknownProgram(t *testing.T) {
	if pid, _, ok := Ancestor(os.Getpid(), "no-such-agent"); ok {
		t.Errorf("Ancestor found pid %d", pid)
	}
}

func TestRuns(t *testing.T) {
	for _, c := range []struct {
		args []string
		want bool
	}{
		{[]string{"codex"}, true},
		{[]string{"/opt/bin/codex", "resume"}, true},
		{[]string{"node", "/usr/bin/codex"}, true},
		{[]string{"sh", "/hooks/codex.sh"}, false},
		{[]string{"sh", "-c", "slarm hook codex"}, false},
		{[]string{"vim", "notes.md", "codex"}, false},
		{nil, false},
	} {
		if got := runs(c.args, "codex"); got != c.want {
			t.Errorf("runs(%q) = %v", c.args, got)
		}
	}
}
