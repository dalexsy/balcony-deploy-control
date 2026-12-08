package proof

import (
	"fmt"
	"html"
	"net/http"
	"regexp"
	"strings"
)

var pageAsset = regexp.MustCompile(`(?i)<(?:script|link)\b[^>]*?\s(?:src|href)\s*=\s*["'](/watch-assets/[^"' ]+)["']`)
var flatName = regexp.MustCompile(`^[\w.-]+$`)

func pageRefs(text, version string, popout bool) error {
	prefix := "/watch-assets/releases/" + version + "/"
	required := map[string]bool{"watch.css": false, "watch-video.js": false}
	if popout {
		required["popout.js"] = false
	} else {
		required["viewer-ui.js"] = false
	}
	for _, m := range pageAsset.FindAllStringSubmatch(text, -1) {
		ref := html.UnescapeString(m[1])
		if !strings.HasPrefix(ref, prefix) {
			// A manifest and the public icons may be intentionally unversioned.
			if strings.Contains(ref, "?") || strings.HasPrefix(ref, "/watch-assets/releases/") ||
				strings.HasSuffix(ref, ".js") || strings.HasSuffix(ref, ".css") {
				return fmt.Errorf("document references an incorrect asset version")
			}
			continue
		}
		name := strings.TrimPrefix(ref, prefix)
		if !flatName.MatchString(name) {
			return fmt.Errorf("unexpected canonical asset name")
		}
		if _, ok := required[name]; ok {
			required[name] = true
		}
	}
	for name, present := range required {
		if !present {
			return fmt.Errorf("missing canonical %s", name)
		}
	}
	return nil
}

func verifyPages(origin, version string, session *http.Cookie) error {
	for _, route := range []string{"/watch", "/watch/popout"} {
		body, err := get(origin+route, origin == staging, session)
		if err != nil {
			return err
		}
		if err := pageRefs(string(body), version, route == "/watch/popout"); err != nil {
			return fmt.Errorf("%s: %w", route, err)
		}
	}
	return nil
}
