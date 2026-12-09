// Package publish installs complete, private images for the Go watch reader.
package publish

import (
	"fmt"
	"os"
	"path/filepath"

	"balcony-watch-delivery/bundle"
)

func directory(path string) error {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if resolved != path || !info.IsDir() {
		return fmt.Errorf("expected a real directory: %s", path)
	}
	return nil
}

func regular(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file: %s", path)
	}
	return os.ReadFile(path)
}

// Inspect ALL names, including unexpected managed files on the host. Unmanaged
// live files are outside the versioned namespace; never read or copy those.
func inspect(dir string, want, alternate bundle.Manifest, live bool, visit func(string, []byte) error) error {
	if err := directory(dir); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	count := 0
	for _, entry := range entries {
		name := entry.Name()
		if live && !bundle.Managed(name) {
			continue
		}
		if want[name] == "" {
			return fmt.Errorf("unexpected image entry: %s", name)
		}
		data, err := regular(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		if sum := bundle.Sum(data); sum != want[name] && sum != alternate[name] {
			return fmt.Errorf("image hash mismatch: %s", name)
		}
		if visit != nil {
			if err := visit(name, data); err != nil {
				return err
			}
		}
		count++
	}
	if count != len(want) {
		return fmt.Errorf("incomplete image: %s", dir)
	}
	return nil
}

func writeNew(path string, data []byte) (err error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() {
		if e := f.Close(); err == nil {
			err = e
		}
	}()
	if _, err = f.Write(data); err != nil {
		return err
	}
	return f.Sync()
}
