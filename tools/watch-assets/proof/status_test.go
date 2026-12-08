package proof

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"balcony-watch-delivery/bundle"
)

func healthy(version string, n int) string {
	return fmt.Sprintf(`{"ok":true,"backend":"go","revision":"binary","watchAssetVersion":%q,"playback":"h264","previewMode":"stream","video":{"format":"hls-fmp4","hub":true,"copy":true,"starting":false,"running":true,"initReady":true,"fragmentsSent":%d,"lastChunkAgeMs":100,"remuxFps":null}}`, version, n)
}

func TestLiveStatusChecksActualGoContract(t *testing.T) {
	good := healthy("stamp", 7)
	for _, bad := range [][2]string{{`"ok":true`, `"ok":false`}, {"binary", "other"}, {"stamp", "wrong"}, {"h264", "jpeg"}, {`"stream"`, `"frames"`}, {"hls-fmp4", "jpeg"}, {"100", "8001"}, {"100", "null"}, {"100", "-1"}, {`"fragmentsSent":7`, `"fragmentsSent":0`}, {`"initReady":true`, `"initReady":false`}, {`"starting":false`, `"starting":true`}, {`"hub":true`, `"hub":false`}, {`"copy":true`, `"copy":false`}} {
		if _, err := sample([]byte(strings.Replace(good, bad[0], bad[1], 1)), "binary", "stamp", true); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
}

type responder func(*http.Request) (*http.Response, error)

func (r responder) RoundTrip(q *http.Request) (*http.Response, error) { return r(q) }

func TestStagingRequiresSSOAndAdvancingAuthenticatedStatus(t *testing.T) {
	t.Setenv("AGENT_DRYL_USER", "fixture")
	t.Setenv("AGENT_DRYL_PASS", "private-password")
	old := client.Transport
	t.Cleanup(func() { client.Transport = old })
	for _, mode := range []string{"good", "public", "stalled", "redirect"} {
		health, live := 0, 0
		client.Transport = responder(func(req *http.Request) (*http.Response, error) {
			var body string
			headers := http.Header{}
			headers.Set("X-Dryl-Env", "staging")
			code := 200
			c, e := req.Cookie("dryl_session")
			viewer := req.URL.Path == "/watch" || req.URL.Path == "/watch/popout"
			if e == nil && (req.URL.Host != "balcony.staging.dryl.io" || (req.URL.Path != "/api/live/status" && !viewer)) {
				t.Fatal("session sent to another route")
			}
			switch req.URL.Path {
			case "/api/auth/login-json":
				raw, _ := io.ReadAll(req.Body)
				if req.URL.Scheme != "https" || req.URL.Host != "admin.dryl.io" || req.Method != "POST" || !strings.Contains(string(raw), "private-password") {
					t.Fatal("wrong SSO exchange")
				}
				headers.Add("Set-Cookie", "dryl_session=private-session; Path=/; Secure; HttpOnly")
			case "/watch", "/watch/popout":
				if e != nil || c.Value != "private-session" {
					t.Fatal("viewer page not authenticated")
				}
				body = testPage("stamp", req.URL.Path == "/watch/popout")
			case "/api/health":
				health++
				body = healthy("stamp", health)
			case "/api/live/status":
				if e != nil && mode != "public" {
					code = 401
					break
				}
				if e == nil && c.Value != "private-session" {
					t.Fatal("wrong session")
				}
				if mode == "redirect" {
					code = 302
					headers.Set("Location", "https://untrusted.invalid/?k=private-key")
					break
				}
				if mode != "stalled" || live == 0 {
					live++
				}
				body = healthy("stamp", live)
			default:
				t.Fatal("unexpected request", req.URL.Host)
			}
			return &http.Response{StatusCode: code, Header: headers, Body: io.NopCloser(strings.NewReader(body + " ")), Request: req}, nil
		})
		err := run(&bundle.Bundle{Version: "stamp"}, "binary", staging, 20*time.Millisecond, time.Millisecond)
		if (err == nil) != (mode == "good") {
			t.Errorf("%s: %v", mode, err)
		}
		if err != nil && strings.Contains(err.Error(), "private-") {
			t.Error("credential included in diagnostic")
		}
	}
}
