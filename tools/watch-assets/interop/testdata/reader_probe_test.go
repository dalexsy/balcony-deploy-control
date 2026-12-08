// Compiled by overlay into the *private app's* reader, not a local imitation.
package watchassets

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestControlPublishedImages(t *testing.T) {
	raw, err := os.ReadFile(os.Getenv("INTEROP_HASHES"))
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string]string
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	active := os.Getenv("INTEROP_ACTIVE")
	tree, err := os.ReadFile(os.Getenv("INTEROP_TREE"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range strings.Split(strings.TrimSuffix(string(tree), "\x00"), "\x00") {
		if _, included := want[active][name]; included != managed.MatchString(name) {
			t.Fatal("publisher and reader disagree on static tree entry", name)
		}
	}
	s, err := Load(os.Getenv("INTEROP_ROOT"), active)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.versions) != len(want) {
		t.Fatal("wrong number of loaded images")
	}
	handler := s.Handler(http.NotFoundHandler())
	for stamp, manifest := range want {
		if len(s.versions[stamp]) != len(manifest) {
			t.Fatal("publisher and reader disagree on the managed namespace")
		}
		for name, digest := range manifest {
			paths := []string{URL(stamp, name), Prefix + name + "?v=" + stamp}
			if stamp == active {
				paths = append(paths, Prefix+name)
			}
			for _, path := range paths {
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
				if w.Code != 200 || fmt.Sprintf("%x", sha256.Sum256(w.Body.Bytes())) != digest {
					t.Fatal("reader served wrong bytes:", path)
				}
			}
		}
	}
}
