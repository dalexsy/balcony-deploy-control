package proof

import (
	"fmt"
	"os"
	"time"

	"balcony-watch-delivery/bundle"
)

// Check the origin that was actually restarted, even if the SSH controller
// has gone away. No edge request or session/frame secret is needed.
func Restored(b *bundle.Bundle, revision string) error {
	return restored(b, revision, "http://127.0.0.1:3838", 120*time.Second, 2*time.Second)
}

func restored(b *bundle.Bundle, revision, origin string, budget, interval time.Duration) error {
	return waitServing(b, revision, b.PriorVersion(), origin, true, budget, interval)
}

// Before READY lets the staging controller touch any candidate CDN URL, prove
// the restarted production origin is already serving the immutable candidate.
func Activated(b *bundle.Bundle, revision string) error {
	const origin = "http://127.0.0.1:3838"
	if err := waitServing(b, revision, b.Version, origin, false, 120*time.Second, 2*time.Second); err != nil {
		return err
	}
	return KnownVersions(b, origin)
}

func waitServing(b *bundle.Bundle, revision, version, origin string, prior bool, budget, interval time.Duration) error {
	if version == "" || revision == "" {
		return fmt.Errorf("missing origin identity")
	}
	last := -1
	for deadline := time.Now().Add(budget); time.Now().Before(deadline); time.Sleep(interval) {
		raw, err := get(origin+"/api/health", false, nil)
		if err != nil {
			last = -1
			continue
		}
		n, err := sample(raw, revision, version, false)
		if err != nil {
			last = -1
			continue
		}
		if last >= 0 && n > last {
			if err := assetHashes(b, origin, version, false, prior); err != nil {
				return fmt.Errorf("origin hashes: %w", err)
			}
			fmt.Fprintf(os.Stderr, "Verified origin Go=%s stamp=%s, served hashes and fresh HLS %d→%d\n", revision, version, last, n)
			return nil
		}
		last = n
	}
	return fmt.Errorf("origin did not serve Go=%s stamp=%s with advancing fresh HLS", revision, version)
}
