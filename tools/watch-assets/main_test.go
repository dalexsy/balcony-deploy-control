package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"balcony-watch-delivery/bundle"
)

func installedPair(t *testing.T) (string, *bundle.Bundle, string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	old, next := "20260101000000-aaaaaaaaaa", "20261208000000-bbbbbbbbbb"
	stamp := func(v string) []byte { return []byte(`export const WATCH_ASSET_VERSION = "` + v + `";` + "\n") }
	entry := bundle.Static + "viewer-ui.js"
	b := &bundle.Bundle{Base: strings.Repeat("a", 40), SHA: strings.Repeat("b", 40), Version: next,
		Files: []bundle.File{{Path: entry, Old: []byte("old"), New: []byte("new")},
			{Path: bundle.Stamp, Old: stamp(old), New: stamp(next)}},
		Before: bundle.Manifest{"viewer-ui.js": bundle.Sum([]byte("old")), "watch.css": bundle.Sum([]byte("css"))},
		After:  bundle.Manifest{"viewer-ui.js": bundle.Sum([]byte("new")), "watch.css": bundle.Sum([]byte("css"))}}
	for name, data := range map[string][]byte{entry: []byte("old"), bundle.Static + "watch.css": []byte("css"), bundle.Stamp: stamp(old)} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	return root, b, filepath.Join(root, entry)
}

func TestTransactionRequiresPositivePublicProof(t *testing.T) {
	for _, tt := range []struct {
		name, reply, end string
		restartFails     bool
		calls            int
	}{
		{"verified", "ACCEPT sha\n", "new", false, 1},
		{"lost connection", "", "old", false, 2},
		{"different artifact", "ACCEPT other\n", "old", false, 2},
		{"failed restart", "ACCEPT sha\n", "old", true, 2},
		{"wrong origin bytes", "ACCEPT sha\n", "old", false, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root, b, path := installedPair(t)
			n, verifiedOld := 0, false
			var ready bytes.Buffer
			e := transaction(context.Background(), root, b, "sha", strings.NewReader(tt.reply), &ready, func() error {
				n++
				if n == 1 && tt.restartFails {
					return errors.New("restart failed")
				}
				return nil
			}, func() error {
				if tt.name == "wrong origin bytes" {
					return errors.New("origin candidate hash mismatch")
				}
				return nil
			}, func() error {
				verifiedOld = true
				data, e := os.ReadFile(path)
				if e != nil || string(data) != "old" || n != 2 {
					t.Fatal("verified before restore/restart")
				}
				return nil
			})
			if verifiedOld != (tt.end == "old") {
				t.Fatal("unexpected rollback verification")
			}
			if (tt.restartFails || tt.name == "wrong origin bytes") && ready.Len() != 0 {
				t.Fatal("edge proof was invited before origin verification")
			}
			if (e == nil) != (tt.end == "new") || n != tt.calls {
				t.Fatalf("err=%v restarts=%d", e, n)
			}
			data, e := os.ReadFile(path)
			if e != nil || string(data) != tt.end {
				t.Fatalf("bytes=%q err=%v", data, e)
			}
		})
	}
}

func TestRestorationProofFailureIsReported(t *testing.T) {
	want := errors.New("old bytes not served")
	root, b, _ := installedPair(t)
	err := transaction(context.Background(), root, b, "sha", strings.NewReader(""), &bytes.Buffer{}, func() error { return nil }, func() error { return nil }, func() error { return want })
	if !errors.Is(err, want) {
		t.Fatalf("lost rollback proof failure: %v", err)
	}
}
