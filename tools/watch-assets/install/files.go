// Package install performs compare-and-replace on the reviewed files only.
package install

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"balcony-watch-delivery/bundle"
)

func current(root string, f bundle.File) ([]byte, os.FileMode, error) {
	path := filepath.Join(root, filepath.FromSlash(f.Path))
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, 0, err
	}
	if resolved != path {
		return nil, 0, fmt.Errorf("symlink not eligible: %s", path)
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, 0, err
	}
	if !info.Mode().IsRegular() {
		return nil, 0, fmt.Errorf("not a regular file: %s", path)
	}
	b, err := os.ReadFile(path)
	return b, info.Mode().Perm(), err
}

func replace(root string, f bundle.File, old, new []byte) error {
	data, mode, err := current(root, f)
	if err != nil {
		return err
	}
	if !bytes.Equal(data, old) {
		return fmt.Errorf("concurrent edit: %s", f.Path)
	}
	path := filepath.Join(root, filepath.FromSlash(f.Path))
	tmp, err := os.CreateTemp(filepath.Dir(path), ".watch-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(new); err == nil {
		err = tmp.Chmod(mode)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Restore handles interrupted installs as well as fully applied ones. Never
// replace an unrelated third image, even while rolling back after a proof failure.
func Restore(root string, files []bundle.File) error {
	// A later deployment can share some bytes with this one. Do not start
	// reverting that deployment just because the first file happens to match.
	for _, f := range files {
		data, _, err := current(root, f)
		if err != nil {
			return err
		}
		if !bytes.Equal(data, f.Old) && !bytes.Equal(data, f.New) {
			return fmt.Errorf("rollback conflict: %s", f.Path)
		}
	}
	var errs []error
	for _, f := range files {
		data, _, err := current(root, f)
		if err == nil && !bytes.Equal(data, f.Old) {
			err = replace(root, f, f.New, f.Old)
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func Apply(root string, files []bundle.File) error {
	for _, f := range files {
		data, _, err := current(root, f)
		if err != nil {
			return err
		}
		if !bytes.Equal(data, f.Old) {
			return fmt.Errorf("base mismatch; no files installed: %s", f.Path)
		}
	}
	for i, f := range files {
		if err := replace(root, f, f.Old, f.New); err != nil {
			return errors.Join(err, Restore(root, files[:i]))
		}
	}
	return nil
}
