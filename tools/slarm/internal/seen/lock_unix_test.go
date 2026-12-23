//go:build unix

package seen

import (
	"path/filepath"
	"testing"
	"time"
)

func TestLockExcludesASecondHolderUntilUnlocked(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "seen.json")
	unlock := Lock(path)

	got := make(chan struct{})
	go func() {
		defer Lock(path)()
		close(got)
	}()
	select {
	case <-got:
		t.Fatal("second Lock returned while the first was held")
	case <-time.After(50 * time.Millisecond):
	}
	unlock()
	select {
	case <-got:
	case <-time.After(2 * time.Second):
		t.Fatal("second Lock never acquired after unlock")
	}
}
