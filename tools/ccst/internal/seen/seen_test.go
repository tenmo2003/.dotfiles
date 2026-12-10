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
