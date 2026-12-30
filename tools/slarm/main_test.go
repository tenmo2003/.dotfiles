package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"slarm/internal/seen"
	"slarm/internal/session"
	"slarm/internal/term"
)

func TestPickArgsLetTheQueryMoveTheCursor(t *testing.T) {
	args := pickArgs("/tmp/fzf.sock", flagAction("slarm", "/tmp/list"))

	for _, banned := range []string{"--no-sort", "--track"} {
		if slices.Contains(args, banned) {
			t.Errorf("pickArgs contains %s, which keeps the cursor off the best match", banned)
		}
	}
	i := slices.Index(args, "--bind")
	if i < 0 || i+1 >= len(args) {
		t.Fatalf("pickArgs has no --bind: %v", args)
	}
	for _, bind := range []string{"change:first", "load:untrack-current"} {
		if !strings.Contains(args[i+1], bind) {
			t.Errorf("--bind %q lacks %s", args[i+1], bind)
		}
	}
	if !slices.Contains(args, "--id-nth=1") {
		t.Errorf("pickArgs lacks --id-nth=1, needed to follow a pane across reloads")
	}
}

func TestRefreshActionTracksTheRowAcrossTheReload(t *testing.T) {
	got := refreshAction("/tmp/it's/list")
	want := "track-current+reload-sync(cat " + shellQuote("/tmp/it's/list") + ")+refresh-preview"
	if got != want {
		t.Errorf("refreshAction = %q, want %q", got, want)
	}
}

func TestFlagActionFlagsThenReloadsWithoutTracking(t *testing.T) {
	got := flagAction("/opt/my bin/slarm", "/tmp/list")
	want := "execute-silent('/opt/my bin/slarm' done {1})+reload-sync('/opt/my bin/slarm' pick-list || cat '/tmp/list')+refresh-preview"
	if got != want {
		t.Errorf("flagAction = %q, want %q", got, want)
	}
	if !slices.Contains(pickArgs("/tmp/fzf.sock", got), "ctrl-d:"+got) {
		t.Error("pickArgs does not bind ctrl-d to the flag action")
	}
}

func TestFlaggableTakesOnlyIdleSessionsInThePane(t *testing.T) {
	all := []session.Session{
		{ID: "idle", Pane: session.Pane{ID: "%1"}, State: session.Idle},
		{ID: "busy", Pane: session.Pane{ID: "%2"}, State: session.Running},
		{ID: "asks", Pane: session.Pane{ID: "%3"}, State: session.Waiting},
	}
	got, err := flaggable(all, "%1")
	if err != nil || len(got) != 1 || got[0].ID != "idle" {
		t.Errorf("flaggable(%%1) = %v, %v", got, err)
	}
	for _, pane := range []string{"%2", "%3", "%9"} {
		if got, err := flaggable(all, pane); err == nil {
			t.Errorf("flaggable(%s) = %v, want an error", pane, got)
		}
	}
}

func TestToggleDoneRoundTripsAndMovesAPaneTogether(t *testing.T) {
	now := time.UnixMilli(1_700_000_000_000)
	finished := now.Add(-time.Hour)
	store, _ := seen.Load(filepath.Join(t.TempDir(), "seen.json"))
	unread := func(id string) bool { return session.IsUnread(session.Idle, finished, store.SeenAt(id)) }

	for _, visible := range []bool{false, true} {
		pane := []session.Session{{ID: "a", Pane: session.Pane{Visible: visible}}, {ID: "b", Pane: session.Pane{Visible: visible}}}
		store.Mark("a", now)
		store.Mark("b", now)

		toggleDone(store, pane, now)
		if !unread("a") || !unread("b") {
			t.Fatalf("visible=%v: seen sessions must become done", visible)
		}

		pane[0].Unread = true
		toggleDone(store, pane, now)
		if unread("a") || unread("b") {
			t.Errorf("visible=%v: a pane with a done session must become seen as a whole", visible)
		}
	}
}

func TestCollectListsABackgroundSessionInItsPane(t *testing.T) {
	panel := testSidebar(t, "100", "home")
	pane := panel.sessions[0].Pane.ID
	tmuxRun(t, "select-pane", "-t", pane, "-T", "✳ Fix login")
	cfg := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	since := time.Now().Add(-time.Minute).UnixMilli()
	write := func(name, body string) {
		t.Helper()
		path := filepath.Join(cfg, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("sessions/1.json", fmt.Sprintf(`{"pid":%d,"sessionId":"viewer","cwd":"/p","tmux":"home:@1.%s","kind":"interactive","status":"idle","statusUpdatedAt":%d}`, os.Getpid(), pane, since))
	write("sessions/2.json", fmt.Sprintf(`{"pid":%d,"sessionId":"bg","name":"Fix login","cwd":"/p","kind":"bg","status":"idle","statusUpdatedAt":%d}`, os.Getppid(), since))
	write("projects/p/bg.jsonl", `{"type":"ai-title","aiTitle":"Login is broken"}`)
	write("projects/p/viewer.jsonl", `{"type":"last-prompt","lastPrompt":"hi"}`+"\n"+`{"type":"continued-in"}`)

	expect := func(id string, unread bool) {
		t.Helper()
		all, err := collect()
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(all, func(s session.Session) bool { return s.Pane.ID == pane })
		if i < 0 || all[i].ID != id || all[i].Unread != unread {
			t.Fatalf("collect() = %+v, want %s in %s with unread %v", all, id, pane, unread)
		}
	}
	expect("bg", false)
	for _, unread := range []bool{true, false} {
		if err := flagDone(pane); err != nil {
			t.Fatal(err)
		}
		expect("bg", unread)
	}
	panel.reload()
	panel.sync()
	press(panel, "d")
	expect("bg", true)
	if len(panel.rows) != 1 || !panel.rows[0].Unread {
		t.Errorf("after d the panel lists %+v (%s)", panel.rows, panel.message)
	}
	press(panel, "d")
	expect("bg", false)
	tmuxRun(t, "select-pane", "-t", pane, "-T", "something else")
	expect("viewer", false)
}

func TestTrackSeenMarksOnlyWhatIsVisible(t *testing.T) {
	store, _ := seen.Load(filepath.Join(t.TempDir(), "seen.json"))
	now := time.Now()
	sessions := []session.Session{
		{ID: "visible", State: session.Idle, Since: now.Add(-time.Minute), Pane: session.Pane{ID: "%1", Visible: true}},
		{ID: "hidden", State: session.Idle, Since: now.Add(-time.Minute), Pane: session.Pane{ID: "%2"}},
	}
	trackSeen(store, true, sessions, now)
	if sessions[0].Unread || !sessions[1].Unread {
		t.Errorf("unread = %v, %v, want only the hidden session unread", sessions[0].Unread, sessions[1].Unread)
	}
}

func TestEscapeAloneIsDeliveredAfterAPause(t *testing.T) {
	reads, events := make(chan []byte), make(chan []term.Event, 4)
	go parseInput(reads, term.Events, events)
	defer close(reads)
	next := func() []term.Event {
		t.Helper()
		select {
		case es := <-events:
			return es
		case <-time.After(2 * time.Second):
			t.Fatal("no event")
			return nil
		}
	}
	reads <- []byte("\x1b")
	if got := next(); !slices.Equal(got, []term.Event{{Char: 0x1b}}) {
		t.Errorf("esc gave %v", got)
	}
	reads <- []byte("\x1b")
	reads <- []byte("[A")
	if got := next(); !slices.Equal(got, []term.Event{{Key: term.Up}}) {
		t.Errorf("a split arrow key gave %v", got)
	}
	reads <- []byte("\x1b[")
	time.Sleep(2 * escapeWait)
	reads <- []byte("A")
	if got := next(); !slices.Equal(got, []term.Event{{Key: term.Up}}) {
		t.Errorf("a slow arrow key gave %v", got)
	}
}

func TestResumingASessionDoesNotMakeItNew(t *testing.T) {
	cfg, state := t.TempDir(), t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	t.Setenv("XDG_STATE_HOME", state)
	t.Setenv("TMUX_TMPDIR", t.TempDir())
	t.Setenv("TMUX", "")
	sent := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	started := time.Now().Add(-time.Hour)
	message := func(at time.Time) string {
		return fmt.Sprintf(`{"type":"assistant","timestamp":%q}`, at.UTC().Format(time.RFC3339)) + "\n"
	}
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	record := func(statusSince time.Time) {
		t.Helper()
		write(filepath.Join(cfg, "sessions", "1.json"), fmt.Sprintf(
			`{"pid":%d,"sessionId":"a","status":"idle","startedAt":%d,"statusUpdatedAt":%d}`,
			os.Getpid(), started.UnixMilli(), statusSince.UnixMilli()))
	}
	only := func() session.Session {
		t.Helper()
		all, err := collect()
		if err != nil || len(all) != 1 {
			t.Fatalf("collect() = %+v, %v, want one session", all, err)
		}
		return all[0]
	}
	transcript := filepath.Join(cfg, "projects", "p", "a.jsonl")
	write(filepath.Join(state, "slarm", "seen.json"), `{"other":1}`)
	write(transcript, message(sent))
	record(started)
	for range 2 {
		if got := only(); !got.Since.Equal(sent) || got.Unread {
			t.Errorf("resumed: since %v, unread %v, want %v and read", got.Since, got.Unread, sent)
		}
	}

	write(transcript, message(sent)+message(started.Add(time.Second)))
	if got := only(); got.Unread {
		t.Error("a message Claude wrote while opening the session made it unread")
	}

	finished := time.UnixMilli(time.Now().Add(time.Minute).UnixMilli())
	write(transcript, message(sent)+message(finished))
	record(finished)
	if got := only(); !got.Since.Equal(finished) || !got.Unread {
		t.Errorf("used since: since %v, unread %v, want %v and unread", got.Since, got.Unread, finished)
	}
}

func TestTrackSeenKeepsTheFlagOnAnUntouchedSession(t *testing.T) {
	store, _ := seen.Load(filepath.Join(t.TempDir(), "seen.json"))
	now := time.Now()
	sessions := []session.Session{
		{ID: "resumed", State: session.Idle, Since: now.Add(-time.Hour), Untouched: true, Pane: session.Pane{ID: "%1"}},
	}
	trackSeen(store, true, sessions, now)
	if sessions[0].Unread {
		t.Error("a resumed session must start as read")
	}
	toggleDone(store, sessions, now)
	trackSeen(store, true, sessions, now)
	if !sessions[0].Unread {
		t.Error("flagging a resumed session must keep it unread")
	}
}

func TestCollectDatesASessionByItsLastUse(t *testing.T) {
	now := time.UnixMilli(time.Now().UnixMilli())
	sent, opened, later := now.Add(-48*time.Hour), now.Add(-time.Hour), now.Add(-time.Minute)
	never := time.UnixMilli(0)
	message := func(at time.Time) string {
		return fmt.Sprintf(`{"type":"user","timestamp":%q}`, at.UTC().Format(time.RFC3339Nano))
	}
	for name, tt := range map[string]struct {
		status              string
		started, switchedTo time.Time
		statusSince         time.Time
		transcript          string
		want                time.Time
	}{
		"switched to in a running Claude": {"idle", now.Add(-72 * time.Hour), opened, opened, message(sent), sent},
		"only a command since resuming":   {"idle", opened, never, opened, message(sent) + "\n" + message(later), opened},
		"running again":                   {"busy", opened, never, later, message(sent), later},
		"new, no message yet":             {"idle", opened, never, opened, "", opened},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := t.TempDir()
			t.Setenv("CLAUDE_CONFIG_DIR", cfg)
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			t.Setenv("TMUX_TMPDIR", t.TempDir())
			t.Setenv("TMUX", "")
			for path, body := range map[string]string{
				"sessions/1.json": fmt.Sprintf(`{"pid":%d,"sessionId":"a","status":%q,"startedAt":%d,"sessionSince":%d,"statusUpdatedAt":%d}`,
					os.Getpid(), tt.status, tt.started.UnixMilli(), tt.switchedTo.UnixMilli(), tt.statusSince.UnixMilli()),
				"projects/p/a.jsonl": tt.transcript,
			} {
				path = filepath.Join(cfg, path)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			all, err := collect()
			if err != nil || len(all) != 1 {
				t.Fatalf("collect() = %+v, %v, want one session", all, err)
			}
			if !all[0].Since.Equal(tt.want) {
				t.Errorf("since = %v, want %v", all[0].Since, tt.want)
			}
		})
	}
}
