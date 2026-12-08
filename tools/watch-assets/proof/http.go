// Package proof binds playback checks to the independent Go and browser versions.
package proof

import (
	"fmt"
	"io"
	"net/http"
	"path"
	"time"

	"balcony-watch-delivery/bundle"
)

var client = http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func get(url string, stage bool, cookie *http.Cookie) ([]byte, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cache-Control", "no-cache")
	if cookie != nil {
		host := req.URL.Scheme + "://" + req.URL.Host
		viewer := req.URL.Path == "/watch" || req.URL.Path == "/watch/popout"
		status := stage && host == staging && req.URL.Path == "/api/live/status"
		if req.URL.User != nil || (host != staging && host != "https://balcony.dryl.io") || (!viewer && !status) {
			return nil, fmt.Errorf("invalid session destination")
		}
		req.AddCookie(cookie)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s failed", req.URL.Path)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || (stage && resp.Header.Get("X-Dryl-Env") != "staging") {
		return nil, fmt.Errorf("unexpected response %d or environment at %s", resp.StatusCode, req.URL.Path)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 16<<20))
}

func Run(b *bundle.Bundle, revision, origin string) error {
	return run(b, revision, origin, 90*time.Second, 2*time.Second)
}

func run(b *bundle.Bundle, revision, origin string, sustain, interval time.Duration) error {
	stage := origin == staging
	if !stage && origin != "https://balcony.dryl.io" {
		return fmt.Errorf("unknown origin")
	}
	if err := assetHashes(b, origin, b.Version, stage, false); err != nil {
		return err
	}
	var session *http.Cookie
	var err error
	if stage {
		session, err = stageSession()
	} else {
		session, err = viewerSession()
	}
	if err != nil {
		return err
	}
	if err := verifyPages(origin, b.Version, session); err != nil {
		return err
	}
	// fragmentsSent counts retained files; observe growth after restart, then
	// require uninterrupted fresh HLS throughout the entire 90 second sample.
	previous := [2]int{-1, -1}
	advanced := [2]bool{false, !stage}
	routes := []string{"/api/health"}
	if stage {
		routes = append(routes, "/api/live/status")
	}
	for start := time.Now(); ; {
		for i, route := range routes {
			var cookie *http.Cookie
			if i == 1 {
				cookie = session
			}
			raw, err := get(origin+fmt.Sprintf("%s?sample=%d", route, time.Now().UnixNano()), stage, cookie)
			if err != nil {
				return err
			}
			n, err := sample(raw, revision, b.Version, i == 1)
			if err != nil {
				return fmt.Errorf("%s: %w", route, err)
			}
			advanced[i] = advanced[i] || (previous[i] >= 0 && n > previous[i])
			previous[i] = n
		}
		if time.Since(start) >= sustain {
			break
		}
		time.Sleep(interval)
	}
	if !advanced[0] || !advanced[1] {
		return fmt.Errorf("no observed fragment advance after activation")
	}
	fmt.Printf("Verified %s Go=%s assets=%s and 90s fresh HLS on %v\n", origin, revision, b.Version, routes)
	return nil
}

func assetHashes(b *bundle.Bundle, origin, version string, stage, restore bool) error {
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
			data, err := get(origin+ref, stage, nil)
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
