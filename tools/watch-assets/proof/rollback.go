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
	version := b.PriorVersion()
	if version == "" || revision == "" {
		return fmt.Errorf("missing rollback identity")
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
			if err := assetHashes(b, origin, version, false, true); err != nil {
				return fmt.Errorf("rollback hashes: %w", err)
			}
			fmt.Fprintf(os.Stderr, "Verified restored Go=%s stamp=%s, served preimage hashes and fresh HLS %d→%d\n", revision, version, last, n)
			return nil
		}
		last = n
	}
	return fmt.Errorf("rollback origin did not serve Go=%s stamp=%s with advancing fresh HLS", revision, version)
}
