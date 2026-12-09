// Package site verifies the viewer documents and release bytes served by one origin.
package site

import (
	"fmt"
	"io"
	"net/http"
)

const (
	Staging    = "https://balcony.staging.dryl.io"
	Production = "https://balcony.dryl.io"
	Loopback   = "http://127.0.0.1:3838"
)

type Site struct {
	Origin string
	Client *http.Client
}

func (s Site) Get(path string, cookie *http.Cookie) ([]byte, error) {
	req, err := http.NewRequest("GET", s.Origin+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cache-Control", "no-cache")
	if cookie != nil {
		host := req.URL.Scheme + "://" + req.URL.Host
		viewer := req.URL.Path == "/watch" || req.URL.Path == "/watch/popout"
		status := (host == Staging || host == Loopback) && req.URL.Path == "/api/live/status"
		trusted := host == Staging || host == Production || host == Loopback
		if req.URL.User != nil || !trusted || (!viewer && !status) {
			return nil, fmt.Errorf("invalid session destination")
		}
		req.AddCookie(cookie)
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s failed", req.URL.Path)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || (s.Origin == Staging && resp.Header.Get("X-Dryl-Env") != "staging") {
		return nil, fmt.Errorf("unexpected response %d or environment at %s", resp.StatusCode, req.URL.Path)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 16<<20))
}
