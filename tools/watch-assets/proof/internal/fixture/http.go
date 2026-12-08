// Package fixture supplies synthetic HTTP responses for the watch proof tests.
package fixture

import (
	"fmt"
	"net/http"
)

type Responder func(*http.Request) (*http.Response, error)

func (r Responder) RoundTrip(req *http.Request) (*http.Response, error) { return r(req) }

func Page(stamp string, popout bool) string {
	js := "viewer-ui.js"
	if popout {
		js = "popout.js"
	}
	p := "/watch-assets/releases/" + stamp + "/"
	return fmt.Sprintf(`<link rel="stylesheet" href="%swatch.css"><script src="%swatch-video.js"></script><script src="%s%s"></script>`, p, p, p, js)
}

func Status(stamp string, retained, uptime, age int) string {
	return fmt.Sprintf(`{"ok":true,"backend":"go","revision":"binary","watchAssetVersion":%q,"playback":"h264","previewMode":"stream","video":{"format":"hls-fmp4","hub":true,"copy":true,"starting":false,"running":true,"initReady":true,"fragmentsSent":%d,"lastChunkAgeMs":%d,"uptimeMs":%d,"remuxFps":null}}`, stamp, retained, age, uptime)
}
