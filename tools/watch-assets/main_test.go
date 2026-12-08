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
			root, e := filepath.EvalSymlinks(t.TempDir())
			if e != nil {
				t.Fatal(e)
			}
			path := filepath.Join(root, "asset")
			if e = os.WriteFile(path, []byte("old"), 0644); e != nil {
				t.Fatal(e)
			}
			b := bundle.Bundle{Files: []bundle.File{{Path: "asset", Old: []byte("old"), New: []byte("new")}}}
			n, verifiedOld := 0, false
			var ready bytes.Buffer
			e = transaction(context.Background(), root, &b, "sha", strings.NewReader(tt.reply), &ready, func() error {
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
	err := restoreAndRestart(t.TempDir(), &bundle.Bundle{}, func() error { return nil }, func() error { return want })
	if !errors.Is(err, want) {
		t.Fatalf("lost rollback proof failure: %v", err)
	}
}
