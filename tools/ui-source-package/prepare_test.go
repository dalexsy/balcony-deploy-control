package uisrc

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPrepareProducesSourceOnlyPackage(t *testing.T) {
	root := t.TempDir()
	uiRoot := filepath.Join(root, "ui")
	libRel := filepath.Join("ui", "projects", "dryl", "ui")
	lib := filepath.Join(root, libRel)
	writeMinimalUISourceTree(t, lib)
	initGitRepo(t, root, libRel)
	if err := Prepare(uiRoot); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(uiRoot, "dist", "dryl", "ui")
	if err := verify(dest); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "fesm2022")); !os.IsNotExist(err) {
		t.Fatal("fesm2022 must not exist")
	}
}

func initGitRepo(t *testing.T, root, libRel string) {
	t.Helper()
	for _, args := range [][]string{
		{"init"},
		{"add", filepath.ToSlash(libRel) + "/"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

func writeMinimalUISourceTree(t *testing.T, lib string) {
	t.Helper()
	writeFile(t, filepath.Join(lib, "package.json"), `{
  "name": "@dryl/ui",
  "version": "0.0.0-test",
  "peerDependencies": { "@angular/core": "^21.0.0" },
  "dependencies": { "unidecode": "^1.1.0" }
}`)
	writeFile(t, filepath.Join(lib, "src", "public-api.ts"), "export {};\n")
	writeFile(t, filepath.Join(lib, "src", "lib", "styles", "index.scss"), "// styles\n")
	writeFile(t, filepath.Join(lib, "src", "lib", "styles", "_layout.scss"), "// layout\n")
	writeFile(t, filepath.Join(lib, "appearance", "public-api.ts"), "export {};\n")
	writeFile(t, filepath.Join(lib, "theme", "index.ts"), "export {};\n")
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
