package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// patchUISourceConsumerTsconfig adds dom.iterable for AOT when @dryl/ui is TS source.
// Intentionally CI/ephemeral checkout only; do not commit patched tsconfig.json.
func patchUISourceConsumerTsconfig(appRoot string) error {
	appRoot, err := filepath.Abs(appRoot)
	if err != nil {
		return err
	}
	path := filepath.Join(appRoot, "tsconfig.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return err
	}
	opts, ok := doc["compilerOptions"].(map[string]any)
	if !ok {
		return errors.New("tsconfig.json missing compilerOptions")
	}
	lib, ok := opts["lib"].([]any)
	if !ok {
		return errors.New("tsconfig.json compilerOptions.lib must be an array")
	}
	if hasString(lib, "dom.iterable") {
		return nil
	}
	lib = append(lib, "dom.iterable")
	opts["lib"] = lib
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "[activation-check] appended dom.iterable to %s\n", path)
	return nil
}

func hasString(items []any, want string) bool {
	for _, item := range items {
		if s, ok := item.(string); ok && s == want {
			return true
		}
	}
	return false
}
