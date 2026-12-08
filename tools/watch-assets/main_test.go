package main

import (
	"context"
	"errors"
	"io"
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
			n := 0
			e = transaction(context.Background(), root, &b, "sha", strings.NewReader(tt.reply), io.Discard, func() error {
				n++
				if n == 1 && tt.restartFails {
					return errors.New("restart failed")
				}
				return nil
			})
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
