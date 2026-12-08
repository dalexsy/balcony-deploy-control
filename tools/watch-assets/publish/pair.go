package publish

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"balcony-watch-delivery/bundle"
)

const Store = "watch-asset-releases"

func verifyPair(store string, b *bundle.Bundle) error {
	if err := directory(store); err != nil {
		return err
	}
	entries, err := os.ReadDir(store)
	if err != nil {
		return err
	}
	expected := map[string]bundle.Manifest{b.PriorVersion(): b.Before, b.Version: b.After}
	if len(entries) != 2 {
		return fmt.Errorf("invalid release pair in %s", store)
	}
	for _, entry := range entries {
		manifest, ok := expected[entry.Name()]
		if !ok {
			return fmt.Errorf("different release pair retained; not retiring %q", entry.Name())
		}
		if err := inspect(filepath.Join(store, entry.Name()), manifest, nil, false, nil); err != nil {
			return err
		}
	}
	return nil
}

// Prepare runs under the root transaction lock. A retry or interrupted
// rollback may see mixed flat delta files ONLY with an already verified pair.
func Prepare(root string, b *bundle.Bundle, restoring bool) error {
	store := filepath.Join(root, Store)
	live := filepath.Join(root, bundle.Static)
	if _, err := os.Lstat(store); err == nil {
		if err := verifyPair(store, b); err != nil {
			return err
		}
		if err := inspect(live, b.Before, b.After, true, nil); err != nil {
			return err
		}
		return bindStamps(root, b)
	} else if !os.IsNotExist(err) || restoring {
		return fmt.Errorf("required release pair unavailable: %w", err)
	}

	// No reader can discover a partial tree: this sibling is on the same
	// filesystem as the store. Its two direct children are real directories.
	tmp, err := os.MkdirTemp(root, ".watch-pair-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	old, next := filepath.Join(tmp, b.PriorVersion()), filepath.Join(tmp, b.Version)
	for _, dir := range []string{old, next} {
		if err := os.Mkdir(dir, 0700); err != nil {
			return err
		}
	}
	delta := map[string][]byte{}
	for _, f := range b.Files {
		if f.Path != bundle.Stamp {
			delta[strings.TrimPrefix(f.Path, bundle.Static)] = f.New
		}
	}
	err = inspect(live, b.Before, nil, true, func(name string, data []byte) error {
		if err := writeNew(filepath.Join(old, name), data); err != nil {
			return err
		}
		if changed, ok := delta[name]; ok {
			data = changed
		}
		return writeNew(filepath.Join(next, name), data)
	})
	if err != nil {
		return err
	}
	if err := verifyPair(tmp, b); err != nil {
		return err
	}
	if err := bindStamps(root, b); err != nil {
		return err
	}
	for _, dir := range []string{old, next, tmp} {
		if err := SyncDir(dir); err != nil {
			return err
		}
	}
	if err := os.Rename(tmp, store); err != nil {
		return err
	}
	return SyncDir(root)
}
