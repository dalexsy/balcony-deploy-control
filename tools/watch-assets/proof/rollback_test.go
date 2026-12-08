package proof

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"balcony-watch-delivery/bundle"
	"balcony-watch-delivery/proof/internal/fixture"
)

func TestRollbackRequiresRestoredStampServedBytesAndFreshFragments(t *testing.T) {
	const before = "20000101000000-aaaaaaaaaa"
	b := &bundle.Bundle{Version: "future", Files: []bundle.File{
		{Path: bundle.Static + "viewer.js", Old: []byte("original"), New: []byte("replacement")},
		{Path: bundle.Stamp, Old: []byte(`export const WATCH_ASSET_VERSION = "` + before + `";`)},
	}}
	for _, mode := range []string{"good", "new stamp", "frozen", "stale bytes"} {
		t.Run(mode, func(t *testing.T) {
			var samples, assets atomic.Int32
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/health":
					n := int(samples.Add(1))
					if n == 1 {
						w.WriteHeader(503)
						return
					}
					v := before
					if mode == "new stamp" {
						v = b.Version
					}
					uptime, age := 120000+2000*n, 100
					if mode == "frozen" {
						uptime, age = 120000+n, 100+n
					}
					fmt.Fprint(w, fixture.Status(v, 60, uptime, age))
				case "/watch-assets/viewer.js", "/watch-assets/releases/" + before + "/viewer.js":
					if r.URL.Path == "/watch-assets/viewer.js" && r.URL.Query().Get("v") != before {
						t.Error("wrong restore asset URL")
					}
					assets.Add(1)
					if mode == "stale bytes" {
						fmt.Fprint(w, "replacement")
					} else {
						fmt.Fprint(w, "original")
					}
				default:
					t.Errorf("unexpected rollback request %s", r.URL.Path)
				}
			}))
			defer s.Close()
			err := restored(b, "binary", s.URL, 300*time.Millisecond, time.Millisecond)
			if (err == nil) != (mode == "good") {
				t.Errorf("rollback result: %v", err)
			}
			if mode == "good" && assets.Load() != 2 {
				t.Error("restored bytes not verified")
			}
		})
	}
}
