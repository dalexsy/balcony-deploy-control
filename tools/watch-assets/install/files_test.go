package install

import (
	"os"
	"path/filepath"
	"testing"

	"balcony-watch-delivery/bundle"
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
	files := []bundle.File{{Path: "asset", Old: []byte("old"), New: []byte("new")}, {Path: "stamp", Old: []byte("v1"), New: []byte("v2")}}
	write("asset", "old")
	write("stamp", "local")
	write("unrelated", "keep")
	if Apply(root, files) == nil {
		t.Fatal("clobbered local edit")
	}
	check("asset", "old")
	check("stamp", "local")
	write("stamp", "v1")
	if e := Apply(root, files); e != nil {
		t.Fatal(e)
	}
	check("asset", "new")
	check("stamp", "v2")
	if e := Restore(root, files); e != nil {
		t.Fatal(e)
	}
	check("asset", "old")
	check("stamp", "v1")
	write("asset", "new")
	if e := Restore(root, files); e != nil {
		t.Fatal(e)
	}
	check("asset", "old")
	check("stamp", "v1")
	write("asset", "new")
	write("stamp", "third version")
	if e := Restore(root, files); e == nil {
		t.Fatal("clobbered a third version")
	}
	check("asset", "new")
	check("stamp", "third version")
	check("unrelated", "keep")
}
