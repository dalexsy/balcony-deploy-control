package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestRowEstimatorArtifact(t *testing.T) {
	const bundle = "\"use strict\";\nvar RowEstimator = (function () {\n    var ROW_ESTIMATOR_VERSION = \"t-v1\";\n    function liveEstimateFromInputs(input) {}\n    return __toCommonJS(row_estimator_bundle_entry_exports);\n})();\n"
	sum := sha256.Sum256([]byte(bundle))
	hash := hex.EncodeToString(sum[:])[:16]
	for name, c := range map[string]struct {
		body, meta, rel string
		want            bool
	}{
		"valid":    {bundle, `{"estimatorVersion":"t-v1","sourceHash":"` + hash + `"}`, "estimator-bundle/row-estimator.js", true},
		"tampered": {bundle + "x", `{"estimatorVersion":"t-v1","sourceHash":"` + hash + `"}`, "estimator-bundle/row-estimator.js", false},
		"version":  {bundle, `{"estimatorVersion":"o-v1","sourceHash":"` + hash + `"}`, "estimator-bundle/row-estimator.js", false},
		"nometa":   {bundle, "", "estimator-bundle/row-estimator.js", false},
	} {
		root := t.TempDir()
		_ = os.MkdirAll(filepath.Join(root, "estimator-bundle"), 0700)
		if c.meta != "" {
			_ = os.WriteFile(filepath.Join(root, "estimator-bundle/row-estimator.meta.json"), []byte(c.meta), 0600)
		}
		if got := isRowEstimatorArtifact(root, c.rel, []byte(c.body)); got != c.want {
			t.Errorf("%s: got %v want %v", name, got, c.want)
		}
	}
}
