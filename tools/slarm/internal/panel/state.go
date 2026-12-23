package panel

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type State struct {
	Layout   Layout   `json:"layout"`
	Sidebar  int      `json:"sidebar"`
	Selected []string `json:"selected"`
}

func LoadState(path string) State {
	var s State
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &s) != nil {
		s = State{}
	}
	if _, err := ParseLayout(string(s.Layout)); err != nil {
		s.Layout = Grid
	}
	if s.Sidebar <= 0 {
		s.Sidebar = DefaultSidebar
	}
	return s
}

func (s State) Save(path string) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
