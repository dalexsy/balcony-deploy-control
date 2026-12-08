package proof

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"balcony-watch-delivery/bundle"
	"balcony-watch-delivery/proof/internal/fixture"
	"balcony-watch-delivery/proof/site"
)

func TestLiveStatusChecksActualGoContract(t *testing.T) {
	good := fixture.Status("stamp", 7, 120000, 100)
	for _, bad := range [][2]string{
		{`"ok":true`, `"ok":false`}, {"binary", "other"}, {"stamp", "wrong"}, {"h264", "jpeg"}, {`"stream"`, `"frames"`}, {"hls-fmp4", "jpeg"},
		{"100", "8000"}, {"100", "null"}, {"100", "-1"}, {"120000", "null"}, {"120000", "99"}, {`"uptimeMs":120000,`, ""},
		{`"fragmentsSent":7`, `"fragmentsSent":0`}, {`"initReady":true`, `"initReady":false`}, {`"starting":false`, `"starting":true`},
		{`"hub":true`, `"hub":false`}, {`"copy":true`, `"copy":false`},
	} {
		if _, err := sample([]byte(strings.Replace(good, bad[0], bad[1], 1)), "binary", "stamp", true); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
}

func TestStagingRequiresSSOAndAdvancingAuthenticatedStatus(t *testing.T) {
	t.Setenv("AGENT_DRYL_USER", "fixture")
	t.Setenv("AGENT_DRYL_PASS", "private-password")
	old := client.Transport
	t.Cleanup(func() { client.Transport = old })
	for _, mode := range []string{"good", "public", "stalled", "redirect"} {
		health, live := 0, 0
		client.Transport = fixture.Responder(func(req *http.Request) (*http.Response, error) {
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
				body = fixture.Page("stamp", req.URL.Path == "/watch/popout")
			case "/api/health":
				health++
				body = fixture.Status("stamp", 60, 120000+2000*health, 100)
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
				live++
				body = fixture.Status("stamp", 60, 120000+2000*live, 100)
				if mode == "stalled" {
					body = fixture.Status("stamp", 60, 120000+live, 100+live)
				}
			default:
				t.Fatal("unexpected request", req.URL.Host)
			}
			return &http.Response{StatusCode: code, Header: headers, Body: io.NopCloser(strings.NewReader(body + " ")), Request: req}, nil
		})
		err := run(&bundle.Bundle{Version: "stamp"}, "binary", site.Staging, 20*time.Millisecond, time.Millisecond)
		if (err == nil) != (mode == "good") {
			t.Errorf("%s: %v", mode, err)
		}
		if err != nil && strings.Contains(err.Error(), "private-") {
			t.Error("credential included in diagnostic")
		}
	}
}

func TestPrivateFixtureLoopbackUsesAgentSessionWithoutEdge(t *testing.T) {
	t.Setenv("AGENT_DRYL_USER", "fixture")
	t.Setenv("AGENT_DRYL_PASS", "private-password")
	old := client.Transport
	t.Cleanup(func() { client.Transport = old })
	health := 0
	client.Transport = fixture.Responder(func(req *http.Request) (*http.Response, error) {
		headers := http.Header{}
		code, body := 200, ""
		c, e := req.Cookie("dryl_session")
		switch {
		case req.URL.Path == "/api/auth/login-json":
			if req.URL.Host != "admin.dryl.io" {
				t.Fatal("loopback fixture must still mint a real agent cookie")
			}
			headers.Add("Set-Cookie", "dryl_session=private-session; Path=/; Secure; HttpOnly")
		case req.URL.Host != "127.0.0.1:3838":
			t.Fatal("session or asset request left loopback", req.URL.Host, req.URL.Path)
		case req.URL.Path == "/watch" || req.URL.Path == "/watch/popout":
			if e != nil || c.Value != "private-session" {
				t.Fatal("viewer page not authenticated")
			}
			body = fixture.Page("stamp", req.URL.Path == "/watch/popout")
		case strings.HasPrefix(req.URL.Path, "/watch-assets/"):
			body = "asset"
		case req.URL.Path == "/api/health":
			health++
			body = fixture.Status("stamp", 60, 120000+2000*health, 100) + " "
		case req.URL.Path == "/api/live/status":
			t.Fatal("private fixture must not require nginx live/status")
		default:
			t.Fatal("unexpected request", req.URL.Path)
		}
		return &http.Response{StatusCode: code, Header: headers, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
	})
	b := &bundle.Bundle{Version: "stamp", Files: []bundle.File{{Path: "src/server/static/viewer-ui.js", Old: []byte("old"), New: []byte("asset")}}}
	if err := run(b, "binary", site.Loopback, 20*time.Millisecond, time.Millisecond); err != nil {
		t.Fatal(err)
	}
}
