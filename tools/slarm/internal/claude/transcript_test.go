package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

func TestTopicKnowsWhenTheLastMessageWasSent(t *testing.T) {
	const message = `{"type":"user","timestamp":"2026-01-02T03:04:05.678Z"}` + "\n"
	sent := time.Date(2026, 1, 2, 3, 4, 5, 678e6, time.UTC)
	for name, tt := range map[string]struct {
		transcript string
		want       time.Time
	}{
		"reply":              {message + `{"type":"assistant","timestamp":"2026-01-02T03:05:00Z"}`, time.Date(2026, 1, 2, 3, 5, 0, 0, time.UTC)},
		"later bookkeeping":  {message + `{"type":"system","timestamp":"2026-01-09T00:00:00Z"}`, sent},
		"later meta message": {message + `{"type":"user","isMeta":true,"timestamp":"2026-01-09T00:00:00Z"}`, sent},
		"nested user record": {message + `{"type":"progress","data":{"type":"user"},"timestamp":"2026-01-09T00:00:00Z"}`, sent},
		"resumed after an interruption": {message +
			`{"type":"user","message":{"content":[{"type":"tool_result","content":"[Tool call interrupted: the session ended before"}]},"timestamp":"2026-01-09T00:00:00Z"}` + "\n" +
			`{"type":"assistant","message":{"model":"<synthetic>","content":[{"type":"text","text":"No response requested."}]},"timestamp":"2026-01-09T00:00:00Z"}`, sent},
		"later message without time": {message + `{"type":"assistant"}`, sent},
		"message cut off":            {message + `{"type":"assistant","timest`, sent},
		"no message has time":        {`{"type":"user"}`, time.Time{}},
	} {
		if got := scanTopic(strings.NewReader(tt.transcript)).LastMessageAt; !got.Equal(tt.want) {
			t.Errorf("%s: LastMessageAt = %v, want %v", name, got, tt.want)
		}
	}
}
