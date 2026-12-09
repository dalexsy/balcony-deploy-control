package install_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"balcony-watch-delivery/bundle"
	"balcony-watch-delivery/install"
	"balcony-watch-delivery/internal/testrelease"
	"balcony-watch-delivery/publish"
)

func TestFirstPublicationRejectsDriftBeforeAnyFlatChange(t *testing.T) {
	for _, name := range []string{"watch.css", "watch.css.map", "popout.js", "favicon-light.svg", "viewer-surprise.js", "missing"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			b := testrelease.New(t, root)
			if name == "missing" {
				if err := os.Remove(filepath.Join(root, bundle.Static, "watch.css")); err != nil {
					t.Fatal(err)
				}
			} else {
				testrelease.Write(t, root, bundle.Static+name, "host drift")
			}
			if err := install.Apply(root, b); err == nil {
				t.Fatal("accepted incorrect base")
			}
			for _, f := range b.Files {
				got, err := os.ReadFile(filepath.Join(root, f.Path))
				if err != nil || string(got) != string(f.Old) {
					t.Fatal("changed flat file on preflight failure", f.Path)
				}
			}
			if _, err := os.Lstat(filepath.Join(root, publish.Store)); !os.IsNotExist(err) {
				t.Fatal("exposed incomplete store", err)
			}
			if tmp, err := filepath.Glob(filepath.Join(root, ".watch-pair-*")); err != nil || len(tmp) != 0 {
				t.Fatal("left private preparation files", tmp, err)
			}
		})
	}
}

func TestLockAndIdempotentPairVerification(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b := testrelease.New(t, root)
	testrelease.Write(t, root, bundle.Static+".env", "not a browser asset")
	testrelease.Write(t, root, bundle.Static+"site.webmanifest", "unversioned")
	unlock, err := publish.Lock(root)
	if err != nil {
		t.Fatal(err)
	}
	err = install.Apply(root, b)
	unlock()
	if err == nil {
		t.Fatal("second writer acquired lock")
	}
	if err := install.Apply(root, b); err != nil {
		t.Fatal(err)
	}
	for _, ver := range []string{b.PriorVersion(), b.Version} {
		dir := filepath.Join(root, publish.Store, ver)
		files, err := os.ReadDir(dir)
		if err != nil || len(files) != len(b.Before) {
			t.Fatal("unexpected archive contents", err)
		}
		for _, f := range files {
			if !bundle.Managed(f.Name()) {
				t.Fatal("copied non-versioned file", f.Name())
			}
		}
	}
	css := filepath.Join(root, publish.Store, b.Version, "watch.css")
	before, err := os.Stat(css)
	if err != nil {
		t.Fatal(err)
	}
	if err := install.Restore(root, b); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(css)
	if err != nil || !os.SameFile(before, after) {
		t.Fatal("modified store during rollback", err)
	}
	testrelease.Write(t, root, filepath.Join(publish.Store, b.Version, "watch.css"), "conflict")
	if install.Apply(root, b) == nil || install.Restore(root, b) == nil {
		t.Fatal("did not verify unchanged candidate file when reusing pair")
	}
}

func TestNextReleaseRequiresDeliberateRetirementAndPreservesStampBindings(t *testing.T) {
	root := t.TempDir()
	b := testrelease.New(t, root)
	if err := install.Apply(root, b); err != nil {
		t.Fatal(err)
	}
	old := b.PriorVersion()
	next := *b
	next.Base, next.SHA, next.Before = b.SHA, strings.Repeat("c", 40), b.After
	next.Files = []bundle.File{
		{Path: b.Files[0].Path, Old: b.Files[0].New, New: []byte("newer")},
		{Path: bundle.Stamp, Old: b.Files[1].New, New: testrelease.Stamp(old)},
	}
	next.After = bundle.Manifest{}
	for k, v := range next.Before {
		next.After[k] = v
	}
	next.After["viewer.js"] = bundle.Sum(next.Files[0].New)
	next.Version = old
	if install.Apply(root, &next) == nil {
		t.Fatal("accepted conflicting pair")
	}
	next.Version = "20000101123458-cccccccccc"
	next.Files[1].New = testrelease.Stamp(next.Version)
	if install.Apply(root, &next) == nil {
		t.Fatal("silently retired a supported version")
	}
	if err := os.Rename(filepath.Join(root, publish.Store), filepath.Join(root, "deliberately-retired")); err != nil {
		t.Fatal(err)
	}
	next.Version, next.Files[1].New = old, testrelease.Stamp(old)
	if install.Apply(root, &next) == nil {
		t.Fatal("reused a retired stamp for different bytes")
	}
	next.Version = "20000101123458-cccccccccc"
	next.Files[1].New = testrelease.Stamp(next.Version)
	if err := install.Apply(root, &next); err != nil {
		t.Fatal(err)
	}
	if install.Restore(root, b) == nil {
		t.Fatal("obsolete artifact rolled back a later release")
	}
}
