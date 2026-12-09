package bundle

import (
	"fmt"
	"regexp"
	"strings"
)

// Manifest is the complete flat versioned namespace, not just generated JS.
// Keep Managed in sync with balcony-log/server-go/internal/watchassets.
type Manifest map[string]string

var imageName = regexp.MustCompile(`^((viewer|watch|popout)(-[a-z0-9]+)*\.js|watch\.css(\.map)?|(favicon[-a-z0-9]*|apple-touch-icon-dark)\.(svg|png|ico))$`)
var digestRE = regexp.MustCompile(`^[0-9a-f]{64}$`)
var stampedRef = regexp.MustCompile(`/watch-assets/([a-z0-9.-]+)\?v=(?:\$\{WATCH_ASSET_VERSION\}|\{\{ASSET_VERSION\}\})"`)

func Managed(name string) bool { return imageName.MatchString(name) }

func gitManifest(rev string) (Manifest, error) {
	list, err := git("ls-tree", "-z", rev+":"+strings.TrimSuffix(Static, "/"))
	if err != nil {
		return nil, err
	}
	m := Manifest{}
	for _, line := range strings.Split(strings.TrimSuffix(string(list), "\x00"), "\x00") {
		meta, name, ok := strings.Cut(line, "\t")
		if !ok {
			return nil, fmt.Errorf("invalid Git tree entry")
		}
		if !Managed(name) {
			continue
		}
		fields := strings.Fields(meta)
		if len(fields) != 3 || (fields[0] != "100644" && fields[0] != "100755") || fields[1] != "blob" {
			return nil, fmt.Errorf("not a regular Git asset: %s", name)
		}
		raw, err := git("cat-file", "blob", fields[2])
		if err != nil {
			return nil, err
		}
		m[name] = Sum(raw)
	}
	for _, path := range []string{"src/server/routes/watch-html-head.ts", "src/server/watch/templates/popout.html"} {
		doc, err := git("cat-file", "blob", rev+":"+path)
		if err != nil {
			return nil, err
		}
		for _, match := range stampedRef.FindAllSubmatch(doc, -1) {
			if _, ok := m[string(match[1])]; !ok {
				return nil, fmt.Errorf("missing required Git asset %s in %s", match[1], rev)
			}
		}
	}
	return m, nil
}

func (b *Bundle) validateImages() error {
	if len(b.Before) != len(b.After) || b.Before["watch.css"] == "" {
		return fmt.Errorf("incomplete watch image manifests")
	}
	delta := make(map[string]bool)
	for _, f := range b.Files {
		if f.Path != Stamp {
			name := strings.TrimPrefix(f.Path, Static)
			if b.Before[name] != Sum(f.Old) || b.After[name] != Sum(f.New) {
				return fmt.Errorf("image manifest does not match delta: %s", name)
			}
			delta[name] = true
		}
	}
	for name, old := range b.Before {
		new := b.After[name]
		if !Managed(name) || !digestRE.MatchString(old) || !digestRE.MatchString(new) || (old != new) != delta[name] {
			return fmt.Errorf("invalid watch image binding: %s", name)
		}
	}
	return nil
}
