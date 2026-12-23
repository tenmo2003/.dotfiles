package agent

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	codex = Process{Agent: "codex", PID: 10, ProcStart: "100"}
	start = time.UnixMilli(1_800_000_000_000)
)

func at(minutes int) time.Time { return start.Add(time.Duration(minutes) * time.Minute) }

func running(pids map[int]string) procStartFunc {
	return func(pid int) string { return pids[pid] }
}

func save(t *testing.T, dir string, p Process, e Event, now time.Time) {
	t.Helper()
	if err := Save(dir, p, e, now, running(map[int]string{10: "100", 11: "110"})); err != nil {
		t.Fatal(err)
	}
}

func only(t *testing.T, dir string) Record {
	t.Helper()
	got := LoadLive(dir, running(map[int]string{10: "100", 11: "110"}))
	if len(got) != 1 {
		t.Fatalf("LoadLive() = %+v, want one record", got)
	}
	return got[0]
}

func TestATurnIsFollowedFromPromptToFinish(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "agents")
	step := func(minute int, e Event, wantSince int) {
		t.Helper()
		e.SessionID, e.Cwd, e.Pane = "s", "/p", "%1"
		save(t, dir, codex, e, at(minute))
		r := only(t, dir)
		if r.Status != e.Status || !r.Since().Equal(at(wantSince)) {
			t.Errorf("after %+v: %s since %v, want since minute %d", e, r.Status, r.Since(), wantSince)
		}
	}
	step(0, Event{Status: Idle}, 0)
	step(1, Event{Status: Running, Prompt: "first"}, 1)
	step(2, Event{Status: Running}, 1)
	step(3, Event{Status: Waiting}, 3)
	step(4, Event{Status: Running}, 4)
	step(5, Event{Status: Idle}, 5)
	step(6, Event{Status: Idle}, 6)
	step(7, Event{Status: Running, Prompt: "second"}, 7)
	r := only(t, dir)
	if r.FirstPrompt != "first" || r.LastPrompt != "second" || r.Cwd != "/p" || r.Pane != "%1" || r.ID() != "s" {
		t.Errorf("record = %+v", r)
	}
}

func TestANewSessionForgetsTheOldPrompts(t *testing.T) {
	dir := t.TempDir()
	save(t, dir, codex, Event{Status: Running, SessionID: "old", Prompt: "old"}, at(0))
	save(t, dir, codex, Event{Status: Idle, SessionID: "new"}, at(1))
	if r := only(t, dir); r.SessionID != "new" || r.FirstPrompt != "" || r.LastPrompt != "" {
		t.Errorf("record = %+v", r)
	}
	save(t, dir, codex, Event{Status: Ended, SessionID: "old"}, at(2))
	if r := only(t, dir); r.SessionID != "new" || r.Status != Idle {
		t.Errorf("the end of the old session changed the new one: %+v", r)
	}
	save(t, dir, codex, Event{Status: Ended, SessionID: "new"}, at(3))
	if got := paths(dir); len(got) != 0 {
		t.Errorf("an ended session left %v", got)
	}
	save(t, dir, codex, Event{Status: Ended, SessionID: "new"}, at(4))
	if got := paths(dir); len(got) != 0 {
		t.Errorf("ending an absent session wrote %v", got)
	}
}

func TestAnEventKeepsWhatItDoesNotMention(t *testing.T) {
	dir := t.TempDir()
	save(t, dir, codex, Event{Status: Running, SessionID: "s", Prompt: "one", Cwd: "/a", Pane: "%1"}, at(0))
	save(t, dir, codex, Event{Status: Running, Cwd: "/b", Pane: "%2"}, at(1))
	r := only(t, dir)
	if r.SessionID != "s" || r.LastPrompt != "one" || !r.Since().Equal(at(0)) {
		t.Errorf("record = %+v", r)
	}
	if r.Cwd != "/b" || r.Pane != "%2" {
		t.Errorf("the session did not move: %+v", r)
	}
	save(t, dir, codex, Event{Status: Running, SessionID: "other"}, at(2))
	if r := only(t, dir); !r.Since().Equal(at(2)) {
		t.Errorf("a new session is as old as the last one: %v", r.Since())
	}
}

func TestASessionMayNameItselfLate(t *testing.T) {
	dir := t.TempDir()
	save(t, dir, codex, Event{Status: Running, Prompt: "one"}, at(0))
	save(t, dir, codex, Event{Status: Idle, SessionID: "s"}, at(1))
	if r := only(t, dir); r.SessionID != "s" || r.LastPrompt != "one" {
		t.Errorf("record = %+v", r)
	}
	save(t, dir, codex, Event{Status: Ended, SessionID: "s"}, at(2))
	save(t, dir, codex, Event{Status: Idle}, at(3))
	save(t, dir, codex, Event{Status: Ended, SessionID: "s"}, at(4))
	if got := paths(dir); len(got) != 0 {
		t.Errorf("left %v", got)
	}
}

func TestPromptsAreReadableOnlyByTheirOwner(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "agents")
	save(t, dir, codex, Event{Status: Running, Prompt: "secret"}, at(0))
	for path, want := range map[string]os.FileMode{dir: 0o700, paths(dir)[0]: 0o600} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != want {
			t.Errorf("%s: %v, %v, want %v", path, info.Mode().Perm(), err, want)
		}
	}
}

func TestReportsAtTheSameTimeAllSucceed(t *testing.T) {
	dir := t.TempDir()
	alive := running(map[int]string{10: "100"})
	var wg sync.WaitGroup
	for range 40 {
		wg.Go(func() {
			for range 20 {
				if err := Save(dir, codex, Event{Status: Running}, at(0), alive); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	only(t, dir)
}

func TestARecordBelongsToOneProcess(t *testing.T) {
	dir := t.TempDir()
	dead := Process{Agent: "codex", PID: 10, ProcStart: "1"}
	save(t, dir, dead, Event{Status: Running, Prompt: "from a dead process"}, at(0))
	if got := LoadLive(dir, running(map[int]string{10: "100"})); len(got) != 0 {
		t.Errorf("LoadLive() = %+v, want nothing for a reused pid", got)
	}
	save(t, dir, Process{Agent: "omp", PID: 11, ProcStart: "110"}, Event{Status: Idle}, at(1))
	if got := paths(dir); len(got) != 1 {
		t.Errorf("the dead record was kept: %v", got)
	}
	if r := only(t, dir); r.ID() != "omp-11-110" {
		t.Errorf("ID() = %q", r.ID())
	}
}

func TestLongPromptsAreCut(t *testing.T) {
	dir := t.TempDir()
	save(t, dir, codex, Event{Status: Running, Prompt: strings.Repeat("é", maxPrompt+1)}, at(0))
	if r := only(t, dir); r.LastPrompt != strings.Repeat("é", maxPrompt) {
		t.Errorf("kept %d bytes", len(r.LastPrompt))
	}
}

func TestABrokenFileIsIgnoredAndReplaced(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "10.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	save(t, dir, codex, Event{Status: Waiting}, at(0))
	if r := only(t, dir); r.Status != Waiting {
		t.Errorf("record = %+v", r)
	}
}

func TestParseStatus(t *testing.T) {
	for _, want := range []Status{Running, Waiting, Idle, Ended} {
		if got, err := ParseStatus(string(want)); err != nil || got != want {
			t.Errorf("ParseStatus(%s) = %q, %v", want, got, err)
		}
	}
	if _, err := ParseStatus("busy"); err == nil {
		t.Error("ParseStatus(busy) gave no error")
	}
}

func TestASubagentDoesNotReopenAFinishedTurn(t *testing.T) {
	dir := t.TempDir()
	step := func(status Status, subagent bool, want Status) {
		t.Helper()
		save(t, dir, codex, Event{Status: status, SessionID: "s", Subagent: subagent}, at(0))
		if r := only(t, dir); r.Status != want {
			t.Errorf("%s (subagent %v) gave %s, want %s", status, subagent, r.Status, want)
		}
	}
	step(Running, false, Running)
	step(Idle, false, Idle)
	step(Running, true, Idle)
	step(Waiting, true, Waiting)
	step(Running, true, Idle)
	step(Running, false, Running)
	step(Waiting, true, Waiting)
	step(Running, true, Running)
}

func TestASubagentsPromptIsNotTheUsers(t *testing.T) {
	dir := t.TempDir()
	save(t, dir, codex, Event{Status: Running, SessionID: "s", Prompt: "mine"}, at(0))
	save(t, dir, codex, Event{Status: Running, SessionID: "s", Prompt: "its", Subagent: true}, at(1))
	if r := only(t, dir); r.LastPrompt != "mine" {
		t.Errorf("LastPrompt = %q", r.LastPrompt)
	}
}

func TestTheAgentsOwnTitleWins(t *testing.T) {
	dir := t.TempDir()
	save(t, dir, codex, Event{Status: Running, Prompt: "fix it"}, at(0))
	if got := only(t, dir).Title(); got != "fix it" {
		t.Errorf("Title() = %q", got)
	}
	save(t, dir, codex, Event{Status: Running, Title: "Login fix"}, at(1))
	save(t, dir, codex, Event{Status: Running, Title: "Login fixed"}, at(1))
	save(t, dir, codex, Event{Status: Idle}, at(2))
	if got := only(t, dir).Title(); got != "Login fixed" {
		t.Errorf("Title() = %q", got)
	}
}
