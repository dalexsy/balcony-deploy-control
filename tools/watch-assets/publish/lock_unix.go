//go:build linux || darwin

package publish

import (
	"fmt"
	"os"
	"syscall"
)

// The host's external flock spans staging/proof/rollback. This separate lock
// on the install-root inode also serializes direct calls, without stale leases.
func Lock(root string) (func(), error) {
	if err := directory(root); err != nil {
		return nil, err
	}
	f, err := os.Open(root)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("watch root locked: %w", err)
	}
	return func() { f.Close() }, nil
}

func SyncDir(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
