package uisrc

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Prepare assembles file:../dryl/ui/dist/dryl/ui for Angular AOT from tracked
// TypeScript/SCSS/HTML assets only — no ng-packagr output or JS bundles.
func Prepare(uiRoot string) error {
	uiRoot, err := filepath.Abs(uiRoot)
	if err != nil {
		return err
	}
	libDir := filepath.Join(uiRoot, "projects", "dryl", "ui")
	dest := filepath.Join(uiRoot, "dist", "dryl", "ui")
	paths, libPrefix, err := gitTrackedUIPaths(uiRoot)
	if err != nil {
		return err
	}
	repo, err := gitRepoRoot(uiRoot)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	scratch, err := os.MkdirTemp(filepath.Dir(dest), "ui-source-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		return fmt.Errorf("source package requires a fresh build workspace: %s", dest)
	}
	for _, gitPath := range paths {
		if !strings.HasPrefix(gitPath, libPrefix) {
			continue
		}
		rel := strings.TrimPrefix(gitPath, libPrefix)
		src := filepath.Join(repo, filepath.FromSlash(gitPath))
		target := filepath.Join(scratch, filepath.FromSlash(rel))
		if err := copyRegularFile(src, target); err != nil {
			return fmt.Errorf("copy %s: %w", rel, err)
		}
	}
	if err := writeUISourcePackageJSON(scratch, libDir); err != nil {
		return err
	}
	if err := verify(scratch); err != nil {
		return err
	}
	return os.Rename(scratch, dest)
}

func copyRegularFile(src, target string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing symlink %s", src)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	return os.WriteFile(target, data, 0o644)
}

func verify(dest string) error {
	must := []string{
		"package.json",
		"src/public-api.ts",
		"appearance/public-api.ts",
		"theme/index.ts",
		"src/lib/styles/index.scss",
		"src/lib/styles/_layout.scss",
	}
	for _, rel := range must {
		if _, err := os.Stat(filepath.Join(dest, filepath.FromSlash(rel))); err != nil {
			return fmt.Errorf("source package incomplete (%s): %w", rel, err)
		}
	}
	raw, err := os.ReadFile(filepath.Join(dest, "package.json"))
	if err != nil {
		return err
	}
	var pkg struct {
		Name    string                     `json:"name"`
		Exports map[string]json.RawMessage `json:"exports"`
		Effects []string                   `json:"sideEffects"`
	}
	if err := json.Unmarshal(raw, &pkg); err != nil {
		return err
	}
	if pkg.Name != "@dryl/ui" {
		return errors.New("package name is not @dryl/ui")
	}
	for _, sub := range []string{"./styles", "./styles/layout", ".", "./appearance", "./theme"} {
		if _, ok := pkg.Exports[sub]; !ok {
			return fmt.Errorf("exports missing %s", sub)
		}
	}
	hasSCSS := false
	for _, fx := range pkg.Effects {
		if strings.Contains(fx, "scss") {
			hasSCSS = true
			break
		}
	}
	if !hasSCSS {
		return errors.New("sideEffects missing scss")
	}
	return assertNoCompiledArtifacts(dest)
}
