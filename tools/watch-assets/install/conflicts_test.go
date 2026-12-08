package install_test

import (
	"os"
	"path/filepath"
	"testing"

	"balcony-watch-delivery/bundle"
	"balcony-watch-delivery/install"
	"balcony-watch-delivery/internal/testrelease"
	"balcony-watch-delivery/publish"
)

func TestNoArchiveRecoveryWithoutPublishedPair(t *testing.T) {
	root := t.TempDir()
	b := testrelease.New(t, root)
	f := b.Files[0]
	testrelease.Write(t, root, f.Path, string(f.New))
	for _, step := range []func(string, *bundle.Bundle) error{install.Restore, install.Apply} {
		if err := step(root, b); err == nil {
			t.Fatal("adopted an unverified mixed installation")
		}
		if _, err := os.Lstat(filepath.Join(root, publish.Store)); !os.IsNotExist(err) {
			t.Fatal("published partial store")
		}
		got, err := os.ReadFile(filepath.Join(root, f.Path))
		if err != nil || string(got) != string(f.New) {
			t.Fatal("changed flat file", err)
		}
	}
}

func TestSymlinkInUnchangedBaseIsRejected(t *testing.T) {
	root := t.TempDir()
	b := testrelease.New(t, root)
	name := filepath.Join(root, bundle.Static, "watch.css")
	target := filepath.Join(root, "unrelated")
	if err := os.Rename(name, target); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, name); err != nil {
		t.Skipf("symlink not available on test host: %v", err)
	}
	if err := install.Apply(root, b); err == nil {
		t.Fatal("dereferenced symlink despite matching digest")
	}
	if _, err := os.Lstat(filepath.Join(root, publish.Store)); !os.IsNotExist(err) {
		t.Fatal("published invalid pair")
	}
}
