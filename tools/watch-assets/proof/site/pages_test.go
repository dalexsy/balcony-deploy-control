package site

import (
	"strings"
	"testing"

	"balcony-watch-delivery/proof/internal/fixture"
)

func TestCanonicalNormalAndPopout(t *testing.T) {
	for _, popout := range []bool{false, true} {
		text := fixture.Page("stamp", popout)
		if err := pageRefs(text, "stamp", popout); err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{
			fixture.Page("other", popout), fixture.Page("stamp", !popout),
			strings.Replace(text, "/releases/stamp/watch-video.js", "/watch-video.js?v=stamp", 1),
			strings.Replace(text, "/releases/stamp/watch.css", "/watch.css", 1),
		} {
			if pageRefs(bad, "stamp", popout) == nil {
				t.Fatal("accepted incorrect asset references")
			}
		}
	}
}
