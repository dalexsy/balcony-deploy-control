package uisrc

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

var uiSourceExt = map[string]bool{
	".ts": true, ".scss": true, ".html": true,
	".svg": true, ".png": true, ".css": true, ".avif": true,
}

func gitRepoRoot(from string) (string, error) {
	out, err := exec.Command("git", "-C", from, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func gitTrackedUIPaths(uiRoot string) ([]string, string, error) {
	repo, err := gitRepoRoot(uiRoot)
	if err != nil {
		return nil, "", err
	}
	libDir := filepath.Join(uiRoot, "projects", "dryl", "ui")
	libRel, err := filepath.Rel(repo, libDir)
	if err != nil {
		return nil, "", err
	}
	libRel = filepath.ToSlash(libRel)
	out, err := exec.Command("git", "-C", repo, "ls-files", "-z", "--", libRel).Output()
	if err != nil {
		return nil, "", fmt.Errorf("git ls-files: %w", err)
	}
	lines := strings.Split(string(out), "\x00")
	var paths []string
	for _, line := range lines {
		if line == "" {
			continue
		}
		if keepUISourceGitPath(line, libRel) {
			paths = append(paths, line)
		}
	}
	if len(paths) == 0 {
		return nil, "", fmt.Errorf("no tracked @dryl/ui source under %s", libRel)
	}
	return paths, libRel + "/", nil
}

func keepUISourceGitPath(gitPath, libRel string) bool {
	rest, ok := strings.CutPrefix(gitPath, libRel+"/")
	if !ok || strings.HasSuffix(strings.ToLower(rest), ".d.ts") {
		return false
	}
	if strings.HasPrefix(rest, ".storybook/") {
		return false
	}
	if strings.HasSuffix(rest, ".spec.ts") || rest == "documentation.json" {
		return false
	}
	if strings.HasSuffix(rest, "ng-package.json") {
		return false
	}
	if rest == "package.json" {
		return false
	}
	ext := strings.ToLower(filepath.Ext(rest))
	return uiSourceExt[ext]
}
