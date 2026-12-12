package uisrc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceExportFollowsThePinnedSource(t *testing.T) {
	for _, present := range []bool{false, true} {
		root := t.TempDir()
		ui := filepath.Join(root, "ui")
		libRel := filepath.Join("ui", "projects", "dryl", "ui")
		lib := filepath.Join(root, libRel)
		writeMinimalUISourceTree(t, lib)
		const sheet = "src/lib/styles/workspace.scss"
		if present {
			writeFile(t, filepath.Join(lib, sheet), ".dryl-workspace { display: block; }\n")
		}
		initGitRepo(t, root, libRel)
		if err := Prepare(ui); err != nil {
			t.Fatal(err)
		}
		dest := filepath.Join(ui, "dist/dryl/ui")
		b, err := os.ReadFile(filepath.Join(dest, "package.json"))
		if err != nil {
			t.Fatal(err)
		}
		var pkg struct{ Exports map[string]map[string]string }
		if err := json.Unmarshal(b, &pkg); err != nil {
			t.Fatal(err)
		}
		entry, ok := pkg.Exports["./styles/workspace"]
		if ok != present || present && entry["default"] != "./"+sheet {
			t.Fatalf("source present=%t, export=%v", present, entry)
		}
	}
}
