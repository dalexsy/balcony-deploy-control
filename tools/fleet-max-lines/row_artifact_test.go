package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRowEstimatorArtifact(t *testing.T) {
	const path = "estimator-bundle/row-estimator.js"
	const bundle = "\"use strict\";\nvar RowEstimator = (function () {\n    var ROW_ESTIMATOR_VERSION = \"test-v1\";\n    function liveEstimateFromInputs(input) {}\n    return __toCommonJS(row_estimator_bundle_entry_exports);\n})();\n"
	for _, scenario := range []string{"valid", "tampered", "missing-meta", "bad-hash", "wrong-path", "wrong-version"} {
		t.Run(scenario, func(t *testing.T) {
			root := t.TempDir()
			folder := filepath.Join(root, "estimator-bundle")
			if err := os.MkdirAll(folder, 0700); err != nil {
				t.Fatal(err)
			}
			digest := sha256.Sum256([]byte(bundle))
			meta := map[string]string{"estimatorVersion": "test-v1", "sourceHash": hex.EncodeToString(digest[:])[:16]}
			if scenario == "bad-hash" {
				meta["sourceHash"] = "0000000000000000"
			}
			if scenario == "wrong-version" {
				meta["estimatorVersion"] = "other-v1"
			}
			raw, _ := json.Marshal(meta)
			if scenario != "missing-meta" {
				if err := os.WriteFile(filepath.Join(folder, "row-estimator.meta.json"), raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
			body, rel := bundle, path
			if scenario == "tampered" {
				body += "extra code"
			}
			if scenario == "wrong-path" {
				rel = "public/row-estimator.js"
			}
			if got, want := isRowEstimatorArtifact(root, rel, []byte(body)), scenario == "valid"; got != want {
				t.Fatalf("got %v want %v", got, want)
			}
			if scenario == "valid" {
				if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(path)), []byte(body), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(folder, "other.js"), []byte("x"), 0600); err != nil {
					t.Fatal(err)
				}
				hits, err := scan(root)
				if err != nil || len(hits) != 1 || !strings.HasSuffix(hits[0].Path, "other.js") {
					t.Fatalf("%+v %v", hits, err)
				}
			}
		})
	}
}
