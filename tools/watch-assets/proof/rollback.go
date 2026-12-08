package proof

import (
	"fmt"
	"os"
	"time"

	"balcony-watch-delivery/bundle"
	"balcony-watch-delivery/proof/site"
)

// Check the origin that was actually restarted, even if the SSH controller
// has gone away. No edge request or session/frame secret is needed.
func Restored(b *bundle.Bundle, revision string) error {
	return restored(b, revision, site.Loopback, 120*time.Second, 2*time.Second)
}

func restored(b *bundle.Bundle, revision, origin string, budget, interval time.Duration) error {
	return waitServing(b, revision, b.PriorVersion(), origin, true, budget, interval)
}

// Before READY lets the staging controller touch any candidate CDN URL, prove
// the restarted production origin is already serving the immutable candidate.
func Activated(b *bundle.Bundle, revision string) error {
	const origin = site.Loopback
	if err := waitServing(b, revision, b.Version, origin, false, 120*time.Second, 2*time.Second); err != nil {
		return err
	}
	return KnownVersions(b, origin)
}

func waitServing(b *bundle.Bundle, revision, version, origin string, prior bool, budget, interval time.Duration) error {
	if version == "" || revision == "" {
		return fmt.Errorf("missing origin identity")
	}
	server := at(origin)
	var progress hlsProgress
	for deadline := time.Now().Add(budget); time.Now().Before(deadline); time.Sleep(interval) {
		raw, err := server.Get("/api/health", nil)
		if err != nil {
			progress = hlsProgress{}
			continue
		}
		chunk, err := sample(raw, revision, version, false)
		if err != nil || progress.observe(chunk, time.Now()) != nil {
			progress = hlsProgress{}
			continue
		}
		if progress.advanced {
			if err := server.Hashes(b, version, prior); err != nil {
				return fmt.Errorf("origin hashes: %w", err)
			}
			fmt.Fprintf(os.Stderr, "Verified origin Go=%s stamp=%s, served hashes and fresh HLS %d→%d ms\n", revision, version, progress.first.completed, chunk.completed)
			return nil
		}
	}
	return fmt.Errorf("origin did not serve Go=%s stamp=%s with advancing fresh HLS", revision, version)
}
