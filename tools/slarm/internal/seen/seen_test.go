package seen

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "seen.json")
	s, existed := Load(path)
	if existed {
		t.Fatal("missing file must report existed=false")
	}
	at := time.UnixMilli(1_700_000_000_123)
	s.Mark("a", at)
	s.Mark("", at)
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	s2, existed := Load(path)
	if !existed || !s2.SeenAt("a").Equal(at) || s2.Known("") {
		t.Errorf("existed=%v a=%v", existed, s2.SeenAt("a"))
	}
	if !s2.SeenAt("zzz").IsZero() || s2.Known("zzz") {
		t.Error("unknown id must be zero and not known")
	}
}

func TestPruneDropsDeadSessions(t *testing.T) {
	s, _ := Load(filepath.Join(t.TempDir(), "seen.json"))
	s.Mark("live", time.Now())
	s.Mark("dead", time.Now())
	s.Prune(map[string]bool{"live": true})
	if !s.Known("live") || s.Known("dead") {
		t.Errorf("live=%v dead=%v", s.Known("live"), s.Known("dead"))
	}
}

func TestCorruptFileCountsAsMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "seen.json")
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, existed := Load(path)
	if existed || s.Known("a") {
		t.Fatalf("existed=%v", existed)
	}
}

func TestFlagLastsUntilThePaneIsViewedAgain(t *testing.T) {
	now := time.UnixMilli(1_700_000_000_000)
	finished := now.Add(-time.Hour)

	s, _ := Load(filepath.Join(t.TempDir(), "seen.json"))
	s.Mark("hidden", now)
	s.Flag("hidden", false)
	if !finished.After(s.SeenAt("hidden")) {
		t.Fatal("a flagged session must count as never seen")
	}
	s.Observe("hidden", false, now)
	if !finished.After(s.SeenAt("hidden")) {
		t.Error("flag must survive while the pane stays hidden")
	}
	s.Observe("hidden", true, now)
	if !s.SeenAt("hidden").Equal(now) {
		t.Error("viewing the pane must clear the flag")
	}
}

func TestFlagOnAVisiblePaneSurvivesThatView(t *testing.T) {
	now := time.UnixMilli(1_700_000_000_000)
	finished := now.Add(-time.Hour)
	path := filepath.Join(t.TempDir(), "seen.json")

	s, _ := Load(path)
	s.Mark("shown", now)
	s.Flag("shown", true)
	s.Observe("shown", true, now)
	if !finished.After(s.SeenAt("shown")) {
		t.Fatal("flag must survive the view it was set in")
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	s, _ = Load(path)
	s.Observe("shown", false, now)
	s.Observe("shown", true, now)
	if !s.SeenAt("shown").Equal(now) {
		t.Error("coming back to the pane must clear the flag")
	}
}

func TestObserveIgnoresHiddenPanes(t *testing.T) {
	s, _ := Load(filepath.Join(t.TempDir(), "seen.json"))
	s.Observe("a", false, time.Now())
	if s.Known("a") {
		t.Error("a hidden pane must not be marked seen")
	}
}
