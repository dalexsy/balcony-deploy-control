// Package install performs compare-and-replace on the reviewed files only.
package install

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"balcony-watch-delivery/bundle"
	"balcony-watch-delivery/publish"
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

func replace(root string, f bundle.File, old, new []byte) (renamed bool, err error) {
	data, mode, err := current(root, f)
	if err != nil {
		return false, err
	}
	if !bytes.Equal(data, old) {
		return false, fmt.Errorf("concurrent edit: %s", f.Path)
	}
	path := filepath.Join(root, filepath.FromSlash(f.Path))
	tmp, err := os.CreateTemp(filepath.Dir(path), ".watch-*")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(new); err == nil {
		err = tmp.Chmod(mode)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return false, err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return false, err
	}
	return true, publish.SyncDir(filepath.Dir(path))
}

func Apply(root string, b *bundle.Bundle) error   { return change(root, b, false) }
func Restore(root string, b *bundle.Bundle) error { return change(root, b, true) }

func change(root string, b *bundle.Bundle, restoring bool) error {
	if err := b.Validate(); err != nil {
		return err
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	unlock, err := publish.Lock(root)
	if err != nil {
		return err
	}
	defer unlock()
	_, statErr := os.Lstat(filepath.Join(root, publish.Store))
	var writes []bundle.File
	for _, f := range b.Files {
		data, _, err := current(root, f)
		if err != nil {
			return err
		}
		if !bytes.Equal(data, f.Old) && !bytes.Equal(data, f.New) {
			return fmt.Errorf("file conflict: %s", f.Path)
		}
		if os.IsNotExist(statErr) && !bytes.Equal(data, f.Old) {
			return fmt.Errorf("first publication requires complete installed base: %s", f.Path)
		}
		if restoring {
			f.Old, f.New = f.New, f.Old
		}
		if !bytes.Equal(data, f.New) {
			writes = append(writes, f)
		}
	}
	if err := publish.Prepare(root, b, restoring); err != nil {
		return err
	}
	for i, f := range writes { // b.Validate requires stamp last
		if renamed, err := replace(root, f, f.Old, f.New); err != nil {
			// A failed directory sync may follow a successful rename. Only
			// undo our own changes; never overwrite a third-party edit.
			if renamed {
				i++
			}
			for j := i - 1; j >= 0; j-- {
				w := writes[j]
				_, undoErr := replace(root, w, w.New, w.Old)
				err = errors.Join(err, undoErr)
			}
			return err
		}
	}
	return nil
}
