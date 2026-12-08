// Package proof binds playback checks to the independent Go and browser versions.
package proof

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"time"

	"balcony-watch-delivery/bundle"
)

var client = http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func get(url string, stage bool) ([]byte, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || (stage && resp.Header.Get("X-Dryl-Env") != "staging") {
		return nil, fmt.Errorf("unexpected response %d or environment at %s", resp.StatusCode, url)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 16<<20))
}

func Run(b *bundle.Bundle, revision, origin string) error {
	stage := origin == "https://balcony.staging.dryl.io"
	if !stage && origin != "https://balcony.dryl.io" {
		return fmt.Errorf("unknown origin")
	}
	for _, f := range b.Files {
		if f.Path == bundle.Stamp {
			continue
		}
		data, err := get(origin+"/watch-assets/"+path.Base(f.Path)+"?v="+b.Version, stage)
		if err != nil {
			return err
		}
		if bundle.Sum(data) != bundle.Sum(f.New) {
			return fmt.Errorf("wrong served bytes: %s", f.Path)
		}
	}
	// fragmentsSent is a count of retained files: it plateaus when the window
	// is full. Observe it increasing after startup and require fresh health for
	// the full 90 seconds; don't treat Go's null remuxFps as a measurement.
	previous := -1
	advanced := false
	start := time.Now()
	for {
		raw, err := get(origin+fmt.Sprintf("/api/health?sample=%d", time.Now().UnixNano()), stage)
		if err != nil {
			return err
		}
		var h struct {
			OK                                   bool
			Backend, Revision, WatchAssetVersion string
			Video                                struct {
				Running, InitReady bool
				FragmentsSent      int
				LastChunkAgeMs     *int64
			}
		}
		if err = json.Unmarshal(raw, &h); err != nil {
			return err
		}
		v := h.Video
		if !h.OK || h.Revision != revision || h.Backend != "go" || h.WatchAssetVersion != b.Version || !v.Running || !v.InitReady || v.FragmentsSent < 1 || v.LastChunkAgeMs == nil || *v.LastChunkAgeMs < 0 || *v.LastChunkAgeMs > 8000 {
			return fmt.Errorf("unhealthy Go response or wrong identity at %s", origin)
		}
		if previous >= 0 && v.FragmentsSent > previous {
			advanced = true
		}
		previous = v.FragmentsSent
		if time.Since(start) >= 90*time.Second {
			break
		}
		time.Sleep(2 * time.Second)
	}
	if !advanced {
		return fmt.Errorf("no observed fragment advance after activation")
	}
	fmt.Printf("Verified %s Go=%s assets=%s and 90s fresh HLS\n", origin, revision, b.Version)
	return nil
}
