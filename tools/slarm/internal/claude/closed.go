package claude

import (
	"bufio"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type Closed struct {
	ID      string
	Cwd     string
	Topic   Topic
	EndedAt time.Time
}

const headBytes = 16 << 20

func RecentlyClosed(projectsDir string, live map[string]bool, limit int) []Closed {
	var found []transcript
	for _, t := range transcripts(projectsDir) {
		if !live[t.id] {
			found = append(found, t)
		}
	}
	slices.SortFunc(found, func(a, b transcript) int { return b.modified.Compare(a.modified) })

	var closed []Closed
	for _, t := range found {
		if len(closed) >= limit {
			break
		}
		if c, ok := t.resumable(); ok {
			closed = append(closed, c)
		}
	}
	return closed
}

type transcript struct {
	path     string
	id       string
	modified time.Time
}

func (t transcript) resumable() (c Closed, ok bool) {
	cwd, entrypoint := readOrigin(t.path)
	if headless(entrypoint) || !isDir(cwd) {
		return Closed{}, false
	}
	topic := readTopic(t.path)
	if topic.empty() {
		topic = readTopicWithin(t.path, math.MaxInt64)
	}
	if topic.MovedOn || topic.empty() {
		return Closed{}, false
	}
	return Closed{ID: t.id, Cwd: cwd, Topic: topic, EndedAt: t.modified}, true
}

func (t Topic) empty() bool { return t.Title == "" && t.LastPrompt == "" }

func transcripts(projectsDir string) []transcript {
	paths, _ := filepath.Glob(filepath.Join(projectsDir, "*", "*.jsonl"))
	var out []transcript
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		id := strings.TrimSuffix(filepath.Base(path), ".jsonl")
		out = append(out, transcript{path: path, id: id, modified: info.ModTime()})
	}
	return out
}

func readOrigin(path string) (cwd, entrypoint string) {
	f, err := os.Open(path)
	if err != nil {
		return "", ""
	}
	defer f.Close()
	return scanOrigin(io.LimitReader(f, headBytes), filepath.Base(filepath.Dir(path)))
}

func scanOrigin(r io.Reader, projectDir string) (cwd, entrypoint string) {
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadBytes('\n')
		var rec struct {
			Cwd        string `json:"cwd"`
			Entrypoint string `json:"entrypoint"`
		}
		if json.Unmarshal(line, &rec) == nil && rec.Cwd != "" {
			if entrypoint == "" {
				entrypoint = rec.Entrypoint
			}
			if projectDirName(rec.Cwd) == projectDir {
				return rec.Cwd, entrypoint
			}
			if cwd == "" {
				cwd = rec.Cwd
			}
		}
		if err != nil {
			return cwd, entrypoint
		}
	}
}

func projectDirName(cwd string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, cwd)
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
