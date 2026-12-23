package panel

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestStateRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "slarm", "panel.json")
	want := State{Layout: Rows, Sidebar: 44, Selected: []string{"b", "a"}}
	if err := want.Save(path); err != nil {
		t.Fatal(err)
	}
	if got := LoadState(path); !reflect.DeepEqual(got, want) {
		t.Errorf("LoadState = %+v, want %+v", got, want)
	}
}

func TestLoadStateFallsBackToDefaults(t *testing.T) {
	want := State{Layout: Grid, Sidebar: DefaultSidebar}
	path := filepath.Join(t.TempDir(), "panel.json")
	if got := LoadState(path); !reflect.DeepEqual(got, want) {
		t.Errorf("missing file: %+v", got)
	}
	for _, content := range []string{"{broken", `{"layout":"spiral","sidebar":-3}`, `{"layout":"rows","sidebar":"x"}`} {
		os.WriteFile(path, []byte(content), 0o600)
		if got := LoadState(path); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v", content, got)
		}
	}
}
