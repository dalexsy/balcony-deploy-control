package publish

import (
	"fmt"
	"path/filepath"
	"syscall"
)

// Local test hosts: deny sharing on a stable private lock file. The kernel
// releases the handle on exit just like flock on the two Linux delivery hosts.
func Lock(root string) (func(), error) {
	if err := directory(root); err != nil {
		return nil, err
	}
	path, err := syscall.UTF16PtrFromString(filepath.Join(root, ".watch-publisher.lock"))
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(path, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil,
		syscall.OPEN_ALWAYS, syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, fmt.Errorf("watch root lock: %w", err)
	}
	return func() { syscall.CloseHandle(h) }, nil
}

// Windows does not support fsync of directory handles. Delivery runs on Linux.
func SyncDir(string) error { return nil }
