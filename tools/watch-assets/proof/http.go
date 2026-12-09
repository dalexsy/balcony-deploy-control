// Package proof binds playback checks to the independent Go and browser versions.
package proof

import (
	"fmt"
	"net/http"
	"time"

	"balcony-watch-delivery/bundle"
	"balcony-watch-delivery/proof/site"
)

var client = http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func at(origin string) site.Site { return site.Site{Origin: origin, Client: &client} }

func KnownVersions(b *bundle.Bundle, origin string) error {
	return at(origin).KnownVersions(b)
}

func Run(b *bundle.Bundle, revision, origin string) error {
	return run(b, revision, origin, 90*time.Second, 2*time.Second)
}

func run(b *bundle.Bundle, revision, origin string, sustain, interval time.Duration) error {
	stage := origin == site.Staging
	loopback := origin == site.Loopback
	if !stage && !loopback && origin != site.Production {
		return fmt.Errorf("unknown origin")
	}
	server := at(origin)
	if err := server.Hashes(b, b.Version, false); err != nil {
		return err
	}
	var session *http.Cookie
	var err error
	switch {
	case stage:
		session, err = stageSession()
	default:
		// Production and the private fixture both accept a real agent session
		// cookie; the fixture identity mock only checks that the cookie exists.
		session, err = viewerSession()
	}
	if err != nil {
		return err
	}
	if err := server.Pages(b.Version, session); err != nil {
		return err
	}
	routes := []string{"/api/health"}
	if stage {
		routes = append(routes, "/api/live/status")
	}
	progress := make([]hlsProgress, len(routes))
	for start := time.Now(); ; {
		for i, route := range routes {
			var cookie *http.Cookie
			if i == 1 {
				cookie = session
			}
			raw, err := server.Get(fmt.Sprintf("%s?sample=%d", route, time.Now().UnixNano()), cookie)
			if err != nil {
				return err
			}
			chunk, err := sample(raw, revision, b.Version, i == 1)
			if err == nil {
				err = progress[i].observe(chunk, time.Now())
			}
			if err != nil {
				return fmt.Errorf("%s: %w", route, err)
			}
		}
		if time.Since(start) >= sustain {
			break
		}
		time.Sleep(interval)
	}
	for i, p := range progress {
		if !p.advanced {
			return fmt.Errorf("%s: no observed fragment advance after activation", routes[i])
		}
	}
	fmt.Printf("Verified %s Go=%s assets=%s and 90s fresh HLS on %v\n", origin, revision, b.Version, routes)
	return nil
}
