package main

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
)

// Only registry tooling from the app's lock, never app-level npm install:
// its file: dependencies require an Angular library build emitting owned MJS.
func dependencies(path string) error {
	var lock struct {
		Packages map[string]struct{ Version string }
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(raw, &lock); err != nil {
		return err
	}
	version := regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	for _, name := range []string{"tsx", "typescript", "hls.js", "esbuild", "gifenc", "playwright-core", "@types/node"} {
		v := lock.Packages["node_modules/"+name].Version
		if !version.MatchString(v) {
			return fmt.Errorf("missing/invalid locked version: %s", name)
		}
		fmt.Printf("%s@%s\n", name, v)
	}
	return nil
}
