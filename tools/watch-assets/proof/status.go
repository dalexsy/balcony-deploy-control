package proof

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"

	"balcony-watch-delivery/proof/site"
)

// These fields are emitted by Go's weblog.LiveStatus and stream.Hub.Status.
// remuxFps is intentionally null; fragmentsSent is a retained file count.
type snapshot struct {
	OK                                                          bool
	Backend, Revision, WatchAssetVersion, Playback, PreviewMode string
	Video                                                       struct {
		Format                                  string
		Running, Hub, Copy, InitReady, Starting bool
		FragmentsSent                           int
		LastChunkAgeMs, UptimeMs                *int64
	}
}

func sample(raw []byte, revision, version string, live bool) (chunkTime, error) {
	var s snapshot
	if err := json.Unmarshal(raw, &s); err != nil {
		return chunkTime{}, errors.New("invalid Go status JSON")
	}
	v := s.Video
	if s.Backend != "go" || s.Revision != revision || s.WatchAssetVersion != version {
		return chunkTime{}, errors.New("wrong Go revision or asset stamp")
	}
	if !s.OK {
		return chunkTime{}, errors.New("Go stream not ready")
	}
	if live && (s.Playback != "h264" || s.PreviewMode != "stream") {
		return chunkTime{}, errors.New("live/status is not an H.264 stream")
	}
	if v.Format != "hls-fmp4" || !v.Hub || !v.Copy || !v.Running || v.Starting || !v.InitReady || v.FragmentsSent < 1 ||
		v.LastChunkAgeMs == nil || *v.LastChunkAgeMs < 0 || *v.LastChunkAgeMs >= freshMs || v.UptimeMs == nil || *v.UptimeMs < *v.LastChunkAgeMs {
		return chunkTime{}, errors.New("missing or stale completed HLS fragments")
	}
	return chunkTime{uptime: *v.UptimeMs, completed: *v.UptimeMs - *v.LastChunkAgeMs}, nil
}

// Use the same SSO origin as the app's authenticated browser checks. Cookies
// stay in memory; no frame key, URL parameter, response body or redirect is logged.
func stageSession() (*http.Cookie, error) {
	resp, err := client.Get(site.Staging + "/api/live/status")
	if err != nil {
		return nil, errors.New("staging live/status unavailable")
	}
	resp.Body.Close()
	switch resp.StatusCode {
	case 401, 403, 302, 303, 307, 308:
	default:
		return nil, fmt.Errorf("anonymous staging live/status: expected auth challenge, got HTTP %d", resp.StatusCode)
	}
	return viewerSession()
}

func viewerSession() (*http.Cookie, error) {
	return login("https://admin.dryl.io/api/auth/login-json", os.Getenv("AGENT_DRYL_USER"), os.Getenv("AGENT_DRYL_PASS"))
}

func login(endpoint, user, pass string) (*http.Cookie, error) {
	if user == "" || pass == "" {
		return nil, errors.New("staging status requires agent SSO credentials")
	}
	raw, _ := json.Marshal(map[string]string{"username": user, "password": pass})
	req, err := http.NewRequest("POST", endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "balcony-watch-delivery/1")
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("could not reach SSO")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("SSO login HTTP %d", resp.StatusCode)
	}
	for _, c := range resp.Cookies() {
		if c.Name == "dryl_session" && c.Valid() == nil && c.Value != "" {
			return &http.Cookie{Name: c.Name, Value: c.Value}, nil
		}
	}
	return nil, errors.New("SSO returned no session cookie")
}
