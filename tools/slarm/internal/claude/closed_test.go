package claude

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRecentlyClosedListsWhatCanBeResumedNewestFirst(t *testing.T) {
	projects, cwd := t.TempDir(), t.TempDir()
	now := time.Now().Truncate(time.Second)
	write := func(id string, age time.Duration, dir, entrypoint string, more ...string) {
		t.Helper()
		folder := filepath.Join(projects, projectDirName(dir))
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		lines := append([]string{`{"type":"mode"}`, fmt.Sprintf(`{"type":"user","cwd":%q,"entrypoint":%q}`, dir, entrypoint)}, more...)
		path := filepath.Join(folder, id+".jsonl")
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, now, now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	const title = `{"type":"ai-title","aiTitle":"Fix login"}`
	const prompt = `{"type":"last-prompt","lastPrompt":"go"}`
	write("oldest", 3*time.Hour, cwd, "cli", title)
	write("newest", time.Hour, cwd, "cli", title, prompt)
	write("untitled", 2*time.Hour, cwd, "cli", prompt)
	write("live", 0, cwd, "cli", title)
	write("headless", 0, cwd, "sdk-cli", title)
	write("empty", 0, cwd, "cli", `{"type":"last-prompt","leafUuid":"x"}`)
	write("moved-on", 0, cwd, "cli", title, `{"type":"continued-in"}`)
	write("dir-gone", 0, filepath.Join(cwd, "gone"), "cli", title)

	closed := slices.Collect(RecentlyClosed(projects, map[string]bool{"live": true}))
	var ids []string
	for _, c := range closed {
		ids = append(ids, c.ID)
	}
	if got, want := ids, []string{"newest", "untitled", "oldest"}; !slices.Equal(got, want) {
		t.Errorf("RecentlyClosed = %v, want %v", got, want)
	}

	got := closed[0]
	want := Closed{ID: "newest", Cwd: cwd, Topic: Topic{Title: "Fix login", LastPrompt: "go"}, EndedAt: now.Add(-time.Hour)}
	if !got.EndedAt.Equal(want.EndedAt) || got.Cwd != want.Cwd || got.Topic != want.Topic {
		t.Errorf("newest = %+v, want %+v", got, want)
	}
}

func TestScanOriginPrefersTheDirectoryTheProjectIsNamedAfter(t *testing.T) {
	lines := `{"type":"user","cwd":"/p/.wt/x","entrypoint":"cli"}` + "\n" + `{"type":"user","cwd":"/p/app.v2","entrypoint":"cli"}`
	for project, want := range map[string]string{"-p-app-v2": "/p/app.v2", "-elsewhere": "/p/.wt/x"} {
		cwd, entrypoint := scanOrigin(strings.NewReader(lines), project)
		if cwd != want || entrypoint != "cli" {
			t.Errorf("%s: scanOrigin = %q, %q, want %q", project, cwd, entrypoint, want)
		}
	}
	if cwd, _ := scanOrigin(strings.NewReader("not json\n"), "-p"); cwd != "" {
		t.Errorf("a transcript without a directory gave %q", cwd)
	}
}

func TestScanOriginKeepsTheEntrypointTheSessionStartedWith(t *testing.T) {
	lines := `{"type":"user","cwd":"/p/.wt/x","entrypoint":"sdk-cli"}` + "\n" + `{"type":"user","cwd":"/p/App","entrypoint":"cli"}`
	cwd, entrypoint := scanOrigin(strings.NewReader(lines), "-p-App")
	if cwd != "/p/App" || entrypoint != "sdk-cli" {
		t.Errorf("scanOrigin = %q, %q, want /p/App started by sdk-cli", cwd, entrypoint)
	}
}

func TestRecentlyClosedLooksPastLargeRecords(t *testing.T) {
	projects, cwd := t.TempDir(), t.TempDir()
	file := filepath.Join(cwd, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	large := fmt.Sprintf(`{"type":"assistant","x":%q}`, strings.Repeat("x", 2<<20))
	const title = `{"type":"ai-title","aiTitle":"Fix login"}`
	origin := func(dir string) string { return fmt.Sprintf(`{"type":"user","cwd":%q,"entrypoint":"cli"}`, dir) }
	for id, lines := range map[string][]string{
		"large-first": {large, origin(cwd), title},
		"large-last":  {origin(cwd), title, large},
		"not-a-dir":   {origin(file), title},
	} {
		folder := filepath.Join(projects, projectDirName(cwd))
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, id+".jsonl"), []byte(strings.Join(lines, "\n")), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var ids []string
	for c := range RecentlyClosed(projects, nil) {
		ids = append(ids, c.ID)
		if c.Topic.Title != "Fix login" {
			t.Errorf("%s has title %q", c.ID, c.Topic.Title)
		}
	}
	slices.Sort(ids)
	if want := []string{"large-first", "large-last"}; !slices.Equal(ids, want) {
		t.Errorf("RecentlyClosed = %v, want %v", ids, want)
	}
}

func TestRecentlyClosedReadsEachTranscriptOnlyWhenReached(t *testing.T) {
	projects, cwd := t.TempDir(), t.TempDir()
	folder := filepath.Join(projects, projectDirName(cwd))
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	for id, age := range map[string]time.Duration{"newer": time.Hour, "older": 2 * time.Hour} {
		path := filepath.Join(folder, id+".jsonl")
		body := fmt.Sprintf(`{"type":"user","cwd":%q,"entrypoint":"cli"}`, cwd) + "\n" + `{"type":"ai-title","aiTitle":"Fix login"}`
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		ended := time.Now().Add(-age)
		if err := os.Chtimes(path, ended, ended); err != nil {
			t.Fatal(err)
		}
	}
	var ids []string
	for c := range RecentlyClosed(projects, nil) {
		ids = append(ids, c.ID)
		if err := os.RemoveAll(filepath.Join(folder, "older.jsonl")); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(ids, []string{"newer"}) {
		t.Errorf("RecentlyClosed = %v, want only newer: older was removed before it was reached", ids)
	}
}

func TestRecentlyClosedHasNoLimitAndStopsWhenAsked(t *testing.T) {
	projects, cwd := t.TempDir(), t.TempDir()
	folder := filepath.Join(projects, projectDirName(cwd))
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"type":"user","cwd":%q,"entrypoint":"cli"}`, cwd) + "\n" + `{"type":"ai-title","aiTitle":"Fix login"}`
	const count = 250
	for i := range count {
		if err := os.WriteFile(filepath.Join(folder, fmt.Sprintf("s%d.jsonl", i)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	closed := RecentlyClosed(projects, nil)
	if got := len(slices.Collect(closed)); got != count {
		t.Errorf("RecentlyClosed gave %d sessions, want %d", got, count)
	}
	for range closed {
		break
	}
}
