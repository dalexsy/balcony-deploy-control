package install

import (
	"os"
	"path/filepath"
	"testing"

	"balcony-watch-delivery/bundle"
	"balcony-watch-delivery/internal/testrelease"
	"balcony-watch-delivery/publish"
)

func TestApplyRestoreDriftAndInterruptedRecovery(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write := func(p, s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, p), []byte(s), 0644); err != nil {
			t.Fatal(err)
		}
	}
	check := func(p, s string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, p))
		if err != nil || string(data) != s {
			t.Fatalf("%s = %q: %v", p, data, err)
		}
	}
	b := testrelease.New(t, root)
	const asset = bundle.Static + "viewer.js"
	stamp := b.Files[len(b.Files)-1]
	write(bundle.Stamp, "local")
	write("unrelated", "keep")
	if Apply(root, b) == nil {
		t.Fatal("clobbered local edit")
	}
	check(asset, "old")
	check(bundle.Stamp, "local")
	write(bundle.Stamp, string(stamp.Old))
	if e := Apply(root, b); e != nil {
		t.Fatal(e)
	}
	check(asset, "new")
	check(bundle.Stamp, string(stamp.New))
	for _, step := range []func(string, *bundle.Bundle) error{Apply, Restore, Restore} {
		if err := step(root, b); err != nil {
			t.Fatal(err)
		}
		check(filepath.Join(publish.Store, b.Version, "viewer.js"), "new")
		check(filepath.Join(publish.Store, b.PriorVersion(), "viewer.js"), "old")
	}
	check(asset, "old")
	check(bundle.Stamp, string(stamp.Old))
	write(asset, "new")
	if e := Restore(root, b); e != nil {
		t.Fatal(e)
	}
	check(asset, "old")
	check(bundle.Stamp, string(stamp.Old))
	write(asset, "new")
	write(bundle.Stamp, "third version")
	if e := Restore(root, b); e == nil {
		t.Fatal("clobbered a third version")
	}
	check(asset, "new")
	check(bundle.Stamp, "third version")
	check("unrelated", "keep")
}
