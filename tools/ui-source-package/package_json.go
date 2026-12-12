package uisrc

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func writeUISourcePackageJSON(dest, libDir string) error {
	raw, err := os.ReadFile(filepath.Join(libDir, "package.json"))
	if err != nil {
		return err
	}
	var meta struct {
		Name             string            `json:"name"`
		Version          string            `json:"version"`
		Description      string            `json:"description"`
		Keywords         []string          `json:"keywords"`
		Author           string            `json:"author"`
		License          string            `json:"license"`
		PeerDependencies map[string]string `json:"peerDependencies"`
		Dependencies     map[string]string `json:"dependencies"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return err
	}
	if meta.Name != "@dryl/ui" || meta.Version == "" {
		return errors.New("invalid library package.json name/version")
	}
	deps := meta.Dependencies
	if deps == nil {
		deps = map[string]string{}
	}
	if _, ok := deps["tslib"]; !ok {
		deps["tslib"] = "^2.3.0"
	}
	exports := map[string]any{
		".":               exportEntry("./src/public-api.ts"),
		"./appearance":    exportEntry("./appearance/public-api.ts"),
		"./theme":         exportEntry("./theme/index.ts"),
		"./styles":        exportEntry("./src/lib/styles/index.scss"),
		"./styles/layout": exportEntry("./src/lib/styles/_layout.scss"),
		"./package.json":  exportEntry("./package.json"),
	}
	// Older pinned shared-library revisions do not contain this optional entry.
	const workspace = "./src/lib/styles/workspace.scss"
	if _, err := os.Stat(filepath.Join(dest, workspace)); err == nil {
		exports["./styles/workspace"] = exportEntry(workspace)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	pkg := map[string]any{
		"name":             meta.Name,
		"version":          meta.Version,
		"description":      meta.Description,
		"keywords":         meta.Keywords,
		"author":           meta.Author,
		"license":          meta.License,
		"peerDependencies": meta.PeerDependencies,
		"dependencies":     deps,
		"sideEffects":      []string{"*.scss", "*.css"},
		"exports":          exports,
	}
	data, err := json.MarshalIndent(pkg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dest, "package.json"), append(data, '\n'), 0o644)
}

func exportEntry(path string) map[string]string {
	return map[string]string{"default": path}
}

func assertNoCompiledArtifacts(dest string) error {
	forbidden := map[string]bool{".js": true, ".mjs": true, ".map": true, ".d.ts": true}
	return filepath.WalkDir(dest, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink in ui package: %s", path)
		}
		if d.IsDir() {
			base := d.Name()
			if base == "dist" || base == "fesm2022" || base == "node_modules" {
				return fmt.Errorf("forbidden directory in ui package: %s", path)
			}
			return nil
		}
		ext := filepath.Ext(d.Name())
		if forbidden[strings.ToLower(ext)] {
			return fmt.Errorf("compiled artifact in ui package: %s", path)
		}
		return nil
	})
}
