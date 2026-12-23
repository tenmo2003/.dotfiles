//go:build unix

package seen

import (
	"os"
	"path/filepath"
	"syscall"
)

// Lock serializes a load-modify-save of the store at path across slarm processes, so a slow
// refresh cannot write back a map read before another process changed it. It never fails:
// without a lock file the caller proceeds unlocked.
func Lock(path string) (unlock func()) {
	if os.MkdirAll(filepath.Dir(path), 0o700) != nil {
		return func() {}
	}
	f, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return func() {}
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX) != nil {
		f.Close()
		return func() {}
	}
	return func() { f.Close() }
}
