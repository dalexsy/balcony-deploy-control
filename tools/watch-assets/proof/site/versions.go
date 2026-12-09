package site

import (
	"fmt"
	"net/http"
	"path"
	"strings"

	"balcony-watch-delivery/bundle"
)

// Prove old bookmarks and already-open pages still get their own bytes. Check
// only known published URLs at the edge; test unknown stamps on loopback alone.
func (s Site) KnownVersions(b *bundle.Bundle) error {
	if s.Origin != Staging && s.Origin != Production && s.Origin != Loopback {
		return fmt.Errorf("unknown version-proof origin")
	}
	if err := s.Hashes(b, b.PriorVersion(), true); err != nil {
		return err
	}
	if err := s.Hashes(b, b.Version, false); err != nil {
		return err
	}
	if s.Origin != Loopback {
		return nil
	}
	u := s.Origin + "/watch-assets/" + path.Base(b.Files[0].Path) + "?v=19700101000000-0000000000"
	resp, err := s.Client.Get(u)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound || !strings.Contains(strings.ToLower(resp.Header.Get("Cache-Control")), "no-store") {
		return fmt.Errorf("unknown viewer version not rejected as non-cacheable: HTTP %d", resp.StatusCode)
	}
	return nil
}

func (s Site) Hashes(b *bundle.Bundle, version string, restore bool) error {
	for _, f := range b.Files {
		if f.Path == bundle.Stamp {
			continue
		}
		want := f.New
		if restore {
			want = f.Old
		}
		name := path.Base(f.Path)
		for _, ref := range []string{"/watch-assets/releases/" + version + "/" + name, "/watch-assets/" + name + "?v=" + version} {
			data, err := s.Get(ref, nil)
			if err != nil {
				return err
			}
			if bundle.Sum(data) != bundle.Sum(want) {
				return fmt.Errorf("wrong served bytes: %s", ref)
			}
		}
	}
	return nil
}
