// Package seen remembers when the user last looked at each Claude session, so slarm can tell
// a session that finished while they were elsewhere from one they already read.
package seen

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type Store struct {
	path  string
	at    map[string]int64
	dirty bool
}

// DefaultPath is where the store lives: $XDG_STATE_HOME/slarm/seen.json.
func DefaultPath() string {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "slarm", "seen.json")
}

// Load reads the store at path. existed is false when there is no usable file yet, which
// callers use to baseline every live session as seen instead of flagging them all unread.
func Load(path string) (s *Store, existed bool) {
	s = &Store{path: path, at: map[string]int64{}}
	data, err := os.ReadFile(path)
	if err != nil {
		return s, false
	}
	if json.Unmarshal(data, &s.at) != nil || s.at == nil {
		s.at = map[string]int64{}
		return s, false
	}
	return s, true
}

func (s *Store) Mark(id string, t time.Time) {
	if id == "" {
		return
	}
	if ms := t.UnixMilli(); s.at[id] != ms {
		s.at[id] = ms
		s.dirty = true
	}
}

const (
	flagged       int64 = 0
	flaggedInView int64 = -1
)

func (s *Store) Flag(id string, visible bool) {
	if id == "" {
		return
	}
	v := flagged
	if visible {
		v = flaggedInView
	}
	if cur, ok := s.at[id]; !ok || cur != v {
		s.at[id] = v
		s.dirty = true
	}
}

func (s *Store) Observe(id string, visible bool, t time.Time) {
	if v, ok := s.at[id]; ok && v == flaggedInView {
		if !visible {
			s.at[id] = flagged
			s.dirty = true
		}
		return
	}
	if visible {
		s.Mark(id, t)
	}
}

func (s *Store) SeenAt(id string) time.Time {
	ms, ok := s.at[id]
	if !ok {
		return time.Time{}
	}
	return time.UnixMilli(ms)
}

func (s *Store) Known(id string) bool {
	_, ok := s.at[id]
	return ok
}

func (s *Store) Prune(live map[string]bool) {
	for id := range s.at {
		if !live[id] {
			delete(s.at, id)
			s.dirty = true
		}
	}
}

func (s *Store) Save() error {
	if !s.dirty {
		return nil
	}
	data, err := json.Marshal(s.at)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), "seen-*.tmp")
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Rename(f.Name(), s.path)
	}
	if werr != nil {
		os.Remove(f.Name())
		return werr
	}
	s.dirty = false
	return nil
}
