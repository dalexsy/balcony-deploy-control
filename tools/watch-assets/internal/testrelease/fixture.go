// Package testrelease supplies synthetic bytes only; never use private app files as testdata.
package testrelease

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"balcony-watch-delivery/bundle"
)

func Write(t *testing.T, root, path, text string) {
	t.Helper()
	p := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func Stamp(s string) []byte {
	return []byte("export const WATCH_ASSET_VERSION = \"" + s + "\";\n")
}

func New(t *testing.T, root string) *bundle.Bundle {
	t.Helper()
	const old = "20000101123456-aaaaaaaaaa"
	const next = "20000101123457-bbbbbbbbbb"
	b := &bundle.Bundle{Base: strings.Repeat("a", 40), SHA: strings.Repeat("b", 40), Version: next,
		Files: []bundle.File{
			{Path: bundle.Static + "viewer.js", Old: []byte("old"), New: []byte("new")},
			{Path: bundle.Stamp, Old: Stamp(old), New: Stamp(next)},
		}, Before: bundle.Manifest{}, After: bundle.Manifest{}}
	for name, value := range map[string]string{
		"viewer.js": "old", "watch.css": "css", "watch.css.map": "map",
		"favicon-light.svg": "icon", "popout.js": "popout", "watch-video.js": "player",
	} {
		Write(t, root, bundle.Static+name, value)
		b.Before[name], b.After[name] = bundle.Sum([]byte(value)), bundle.Sum([]byte(value))
	}
	b.After["viewer.js"] = bundle.Sum([]byte("new"))
	Write(t, root, bundle.Stamp, string(Stamp(old)))
	return b
}
