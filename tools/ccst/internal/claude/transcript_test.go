package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindTopicTakesLatestRecords(t *testing.T) {
	dir := t.TempDir()
	proj := filepath.Join(dir, "-home-me-app")
	if err := os.Mkdir(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	lines := []string{
		`{"type":"ai-title","aiTitle":"Old title","sessionId":"abc"}`,
		`{"type":"last-prompt","lastPrompt":"first ask","sessionId":"abc"}`,
		`{"type":"ai-title","aiTitle":"New title","sessionId":"abc"}`,
		`{"type":"last-prompt","lastPrompt":"second ask","sessionId":"abc"}`,
		`{"type":"assistant"`,
	}
	if err := os.WriteFile(filepath.Join(proj, "abc.jsonl"), []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}

	got := FindTopic(dir, "abc")
	if got.Title != "New title" || got.LastPrompt != "second ask" {
		t.Errorf("FindTopic() = %+v", got)
	}
	if got := FindTopic(dir, "missing"); got != (Topic{}) {
		t.Errorf("FindTopic(missing) = %+v, want empty", got)
	}
	if got := FindTopic(dir, ""); got != (Topic{}) {
		t.Errorf("FindTopic(\"\") = %+v, want empty", got)
	}
}

func TestReadTopicOnlyScansTheTail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	head := `{"type":"ai-title","aiTitle":"Early title"}` + "\n"
	filler := strings.Repeat(`{"type":"assistant","x":"`+strings.Repeat("y", 1000)+`"}`+"\n", tailBytes/1000+10)
	tail := `{"type":"ai-title","aiTitle":"Recent title"}` + "\n" + `{"type":"last-prompt","lastPrompt":"recent"}` + "\n"
	if err := os.WriteFile(path, []byte(head+filler+tail), 0o644); err != nil {
		t.Fatal(err)
	}
	got := readTopic(path)
	if got.Title != "Recent title" || got.LastPrompt != "recent" {
		t.Errorf("readTopic() = %+v", got)
	}
}

func TestTopicKnowsWhenTheConversationMovedOn(t *testing.T) {
	const moved = `{"type":"continued-in","continuedInSessionId":"b"}` + "\n"
	for name, tt := range map[string]struct {
		transcript string
		want       bool
	}{
		"never moved":     {`{"type":"user"}` + "\n", false},
		"moved":           {`{"type":"user"}` + "\n" + moved + `{"type":"last-prompt","lastPrompt":"x"}` + "\n" + `{"type":"cost-state"}`, true},
		"talked to again": {moved + `{"type":"user"}` + "\n" + `{"type":"assistant"}`, false},
	} {
		if got := scanTopic(strings.NewReader(tt.transcript)).MovedOn; got != tt.want {
			t.Errorf("%s: MovedOn = %v, want %v", name, got, tt.want)
		}
	}
}
