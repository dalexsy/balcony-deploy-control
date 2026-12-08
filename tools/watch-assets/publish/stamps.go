package publish

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"balcony-watch-delivery/bundle"
)

// Keep a stamp bound even after an operator deliberately retires its pair.
// The private index is OUTSIDE the reader's exactly-two-directory namespace.
func bindStamps(root string, b *bundle.Bundle) error {
	index := filepath.Join(root, ".watch-stamp-bindings")
	if err := os.Mkdir(index, 0700); err != nil && !os.IsExist(err) {
		return err
	}
	if err := directory(index); err != nil {
		return err
	}
	for stamp, manifest := range map[string]bundle.Manifest{b.PriorVersion(): b.Before, b.Version: b.After} {
		raw, err := json.Marshal(manifest) // encoding/json sorts string keys
		if err != nil {
			return err
		}
		path, want := filepath.Join(index, stamp), []byte(bundle.Sum(raw))
		if got, err := regular(path); err == nil {
			if !bytes.Equal(got, want) {
				return fmt.Errorf("stamp already bound to different image: %s", stamp)
			}
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		tmp, err := os.MkdirTemp(index, ".binding-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		file := filepath.Join(tmp, "digest")
		if err := writeNew(file, want); err != nil {
			return err
		}
		if err := os.Link(file, path); err != nil { // atomic put, never overwrite
			return err
		}
	}
	if err := SyncDir(index); err != nil {
		return err
	}
	return SyncDir(root)
}
