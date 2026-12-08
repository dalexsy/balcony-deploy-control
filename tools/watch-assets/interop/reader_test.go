package interop_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"balcony-watch-delivery/bundle"
	"balcony-watch-delivery/install"
)

// Opt-in: public control CI has no private app key. Use a clean, pinned app
// checkout with server-go/ present. Never put app bytes in control testdata.
func TestPinnedReader(t *testing.T) {
	app := os.Getenv("WATCH_ASSET_TEST_APP")
	if app == "" {
		t.Skip("set WATCH_ASSET_TEST_APP and WATCH_ASSET_TEST_BASE for private reader interop")
	}
	probe, err := filepath.Abs("testdata/reader_probe_test.go")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(app)
	git := func(args ...string) []byte {
		t.Helper()
		out, err := exec.Command("git", args...).Output()
		if err != nil {
			t.Fatal("git", args, err)
		}
		return out
	}
	sha := strings.TrimSpace(string(git("rev-parse", "HEAD")))
	base := os.Getenv("WATCH_ASSET_TEST_BASE")
	b, err := bundle.Pack(base, sha, sha)
	if err != nil {
		t.Fatal(err)
	}
	root, tmp := t.TempDir(), t.TempDir()
	put := func(path string, data []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	// Pass all Git names (not their private bytes) to the independent reader
	// for a namespace comparison. Materialize only versioned and manifest inputs.
	tree := strings.TrimSuffix(bundle.Static, "/")
	names := git("ls-tree", "--name-only", "-z", base+":"+tree)
	namesPath := filepath.Join(tmp, "tree-names")
	put(namesPath, names)
	for _, name := range strings.Split(strings.TrimSuffix(string(names), "\x00"), "\x00") {
		if !bundle.Managed(name) && name != "site.webmanifest" && name != "android-chrome-192x192-dark.png" && name != "android-chrome-512x512-dark.png" {
			continue
		}
		path := bundle.Static + name
		put(filepath.Join(root, path), git("cat-file", "blob", base+":"+path))
	}
	put(filepath.Join(root, bundle.Stamp), git("cat-file", "blob", base+":"+bundle.Stamp))
	overlay, err := json.Marshal(map[string]any{"Replace": map[string]string{
		filepath.Join(app, "server-go/internal/watchassets/control_probe_test.go"): probe,
	}})
	if err != nil {
		t.Fatal(err)
	}
	overlayPath := filepath.Join(tmp, "overlay.json")
	put(overlayPath, overlay)
	before, after := b.PriorVersion(), b.Version
	reader := func(active string, expected map[string]bundle.Manifest) {
		t.Helper()
		data, err := json.Marshal(expected)
		if err != nil {
			t.Fatal(err)
		}
		want := filepath.Join(tmp, "want.json")
		put(want, data)
		cmd := exec.Command("go", "test", "-C", "server-go", "-overlay", overlayPath,
			"-count=1", "-run", "^TestControlPublishedImages$", "./internal/watchassets")
		cmd.Env = append(os.Environ(), "INTEROP_ROOT="+root, "INTEROP_ACTIVE="+active, "INTEROP_HASHES="+want, "INTEROP_TREE="+namesPath)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("private reader %s: %v\n%s", sha, err, out)
		}
	}
	reader(before, map[string]bundle.Manifest{before: b.Before})
	if err := install.Apply(root, b); err != nil {
		t.Fatal(err)
	}
	pair := map[string]bundle.Manifest{before: b.Before, after: b.After}
	reader(after, pair)
	if err := install.Restore(root, b); err != nil {
		t.Fatal(err)
	}
	reader(before, pair)
	t.Logf("reader %s; %d managed files per image, %d changed entries; bootstrap, activate, rollback", sha, len(b.Before), len(b.Files)-1)
}
