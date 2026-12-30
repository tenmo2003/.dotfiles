package claude

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"
)

type Topic struct {
	Title      string
	LastPrompt string
	// MovedOn is set once the conversation continues in another session.
	MovedOn       bool
	LastMessageAt time.Time
}

// Transcripts can reach many MB; the topic records repeat every turn, so the tail usually has them.
const tailBytes = 512 << 10

func FindTopic(projectsDir, sessionID string) Topic {
	if sessionID == "" {
		return Topic{}
	}
	paths, _ := filepath.Glob(filepath.Join(projectsDir, "*", sessionID+".jsonl"))
	if len(paths) == 0 {
		return Topic{}
	}
	return readTopic(paths[0])
}

func readTopic(path string) Topic { return readTopicWithin(path, tailBytes) }

func readTopicWithin(path string, tail int64) Topic {
	f, err := os.Open(path)
	if err != nil {
		return Topic{}
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return Topic{}
	}
	offset := max(info.Size()-tail, 0)
	return scanTopic(io.NewSectionReader(f, offset, info.Size()-offset))
}

func scanTopic(r io.Reader) Topic {
	data, err := io.ReadAll(r)
	if err != nil {
		return Topic{}
	}
	var t Topic
	var messages [][]byte
	for _, line := range bytes.Split(data, []byte("\n")) {
		isTitle := bytes.Contains(line, []byte(`"type":"ai-title"`))
		isPrompt := bytes.Contains(line, []byte(`"type":"last-prompt"`))
		switch {
		case bytes.Contains(line, []byte(`"type":"continued-in"`)):
			t.MovedOn = true
		case bytes.Contains(line, []byte(`"type":"user"`)), bytes.Contains(line, []byte(`"type":"assistant"`)):
			t.MovedOn = false
			messages = append(messages, line)
		}
		if !isTitle && !isPrompt {
			continue
		}
		var rec struct {
			AITitle    string `json:"aiTitle"`
			LastPrompt string `json:"lastPrompt"`
		}
		if json.Unmarshal(line, &rec) != nil {
			continue
		}
		if isTitle && rec.AITitle != "" {
			t.Title = rec.AITitle
		}
		if isPrompt && rec.LastPrompt != "" {
			t.LastPrompt = rec.LastPrompt
		}
	}
	t.LastMessageAt = lastMessageAt(messages)
	return t
}

// Claude writes these itself when it resumes a session that was cut off in the middle of a turn.
var (
	noResponse      = []byte(`"text":"No response requested."`)
	interruptedCall = []byte(`"content":"[Tool call interrupted: the session ended`)
)

func lastMessageAt(messages [][]byte) time.Time {
	for _, line := range slices.Backward(messages) {
		if bytes.Contains(line, noResponse) || bytes.Contains(line, interruptedCall) {
			continue
		}
		var rec struct {
			Type      string    `json:"type"`
			IsMeta    bool      `json:"isMeta"`
			Timestamp time.Time `json:"timestamp"`
		}
		isMessage := json.Unmarshal(line, &rec) == nil && (rec.Type == "user" || rec.Type == "assistant")
		if isMessage && !rec.IsMeta && !rec.Timestamp.IsZero() {
			return rec.Timestamp
		}
	}
	return time.Time{}
}
