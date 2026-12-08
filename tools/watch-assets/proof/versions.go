package proof

import (
	"fmt"
	"net/http"
	"path"
	"strings"

	"balcony-watch-delivery/bundle"
)

// Prove old bookmarks and already-open pages still get their own bytes. Check
// only known published URLs at the edge; test unknown stamps on loopback alone.
func KnownVersions(b *bundle.Bundle, origin string) error {
	const loopback = "http://127.0.0.1:3838"
	if origin != staging && origin != "https://balcony.dryl.io" && origin != loopback {
		return fmt.Errorf("unknown version-proof origin")
	}
	if err := assetHashes(b, origin, b.PriorVersion(), origin == staging, true); err != nil {
		return err
	}
	if err := assetHashes(b, origin, b.Version, origin == staging, false); err != nil {
		return err
	}
	if origin != loopback {
		return nil
	}
	u := origin + "/watch-assets/" + path.Base(b.Files[0].Path) + "?v=19700101000000-0000000000"
	resp, err := client.Get(u)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound || !strings.Contains(strings.ToLower(resp.Header.Get("Cache-Control")), "no-store") {
		return fmt.Errorf("unknown viewer version not rejected as non-cacheable: HTTP %d", resp.StatusCode)
	}
	return nil
}
