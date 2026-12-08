package site

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"balcony-watch-delivery/bundle"
	"balcony-watch-delivery/proof/internal/fixture"
)

func TestKnownVersionsAcrossRollback(t *testing.T) {
	const old, next = "20000101000000-aaaaaaaaaa", "20000101000001-bbbbbbbbbb"
	b := &bundle.Bundle{Version: next, Files: []bundle.File{
		{Path: bundle.Static + "viewer-ui.js", Old: []byte("base"), New: []byte("candidate")},
		{Path: bundle.Stamp, Old: []byte(fmt.Sprintf("export const WATCH_ASSET_VERSION = %q;", old))},
	}}
	for _, mode := range []string{"good", "old-served-new", "new-served-old", "unknown-served-200", "cacheable-miss"} {
		for _, origin := range []string{Loopback, Staging, Production} {
			askedUnknown := false
			var client http.Client
			client.Transport = fixture.Responder(func(req *http.Request) (*http.Response, error) {
				body, code, cache := "base", 200, "public, max-age=31536000, immutable"
				v := req.URL.Query().Get("v")
				if v == "" {
					v = strings.TrimSuffix(strings.TrimPrefix(req.URL.Path, "/watch-assets/releases/"), "/viewer-ui.js")
				}
				switch v {
				case old:
					if mode == "old-served-new" {
						body = "candidate"
					}
				case next:
					if mode != "new-served-old" {
						body = "candidate"
					}
				default:
					askedUnknown = true
					if mode != "unknown-served-200" {
						code = 404
					}
					if mode != "cacheable-miss" {
						cache = "no-store"
					}
				}
				return &http.Response{StatusCode: code, Header: http.Header{"Cache-Control": {cache}, "X-Dryl-Env": {"staging"}}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
			})
			err := (Site{Origin: origin, Client: &client}).KnownVersions(b)
			public := origin != Loopback
			want := mode == "good" || (public && (mode == "unknown-served-200" || mode == "cacheable-miss"))
			if (err == nil) != want || (askedUnknown && public) {
				t.Fatalf("%s %s: %v, unknown=%v", mode, origin, err, askedUnknown)
			}
		}
	}
}
