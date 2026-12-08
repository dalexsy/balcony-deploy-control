package proof

import (
	"fmt"
	"strings"
	"testing"
)

func testPage(stamp string, popout bool) string {
	js := "viewer-ui.js"
	if popout {
		js = "popout.js"
	}
	p := "/watch-assets/releases/" + stamp + "/"
	return fmt.Sprintf(`<link rel="stylesheet" href="%swatch.css"><script src="%swatch-video.js"></script><script src="%s%s"></script>`, p, p, p, js)
}

func TestCanonicalNormalAndPopout(t *testing.T) {
	for _, popout := range []bool{false, true} {
		text := testPage("stamp", popout)
		if err := pageRefs(text, "stamp", popout); err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{
			testPage("other", popout), testPage("stamp", !popout),
			strings.Replace(text, "/releases/stamp/watch-video.js", "/watch-video.js?v=stamp", 1),
			strings.Replace(text, "/releases/stamp/watch.css", "/watch.css", 1),
		} {
			if pageRefs(bad, "stamp", popout) == nil {
				t.Fatal("accepted incorrect asset references")
			}
		}
	}
}
