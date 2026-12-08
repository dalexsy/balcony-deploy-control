package bundle

import (
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackOnlyChangedGitBlobs(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	g := func(args ...string) string {
		t.Helper()
		c := exec.Command("git", args...)
		c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=fixture", "GIT_COMMITTER_NAME=fixture", "GIT_AUTHOR_EMAIL=test@example.invalid", "GIT_COMMITTER_EMAIL=test@example.invalid")
		b, e := c.CombinedOutput()
		if e != nil {
			t.Fatalf("git %v: %s %v", args, b, e)
		}
		return strings.TrimSpace(string(b))
	}
	write := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	g("init", "-b", "main")
	g("config", "core.autocrlf", "false")
	write("scripts/watch_build_entries.txt", "watch-video.ts\nviewer.ts\n")
	write("src/server/routes/watch-html-head.ts", `href="/watch-assets/favicon-light.svg?v=${WATCH_ASSET_VERSION}"`)
	write("src/server/watch/templates/popout.html", `src="/watch-assets/viewer.js?v={{ASSET_VERSION}}"`)
	write(Static+"watch.css", "unchanged stylesheet")
	write(Static+"favicon-light.svg", "unchanged icon")
	write(Static+"site.webmanifest", "unversioned")
	commit := func(s string) string {
		write(Static+"watch-video.js", s)
		write(Static+"viewer.js", "unchanged")
		raw, _ := json.Marshal(map[string]any{"files": map[string]string{Static + "watch-video.js": Sum([]byte(s)), Static + "viewer.js": Sum([]byte("unchanged"))}})
		write(digests, string(raw))
		h := sha1.Sum([]byte("watch-video.js" + s + "viewer.jsunchanged"))
		write(Stamp, fmt.Sprintf("export const WATCH_ASSET_VERSION = \"20000101123456-%x\";\n", h[:5]))
		g("add", "--all")
		g("commit", "-m", "fixture")
		return g("rev-parse", "HEAD")
	}
	base := commit("old")
	sha := commit("new")
	g("update-ref", "refs/remotes/origin/main", sha)
	b, e := Pack(base, sha)
	if e != nil || len(b.Files) != 2 || b.Files[0].Path != Static+"watch-video.js" || string(b.Files[0].Old) != "old" || string(b.Files[0].New) != "new" {
		t.Fatalf("pack: %v %v", b, e)
	}
	if len(b.Before) != 4 || len(b.After) != 4 || b.Before["watch.css"] != Sum([]byte("unchanged stylesheet")) || b.After["favicon-light.svg"] != Sum([]byte("unchanged icon")) {
		t.Fatal("incomplete or overbroad manifests")
	}
	h := b.After["viewer.js"]
	b.After["viewer.js"] = b.After["watch.css"]
	if b.Validate() == nil {
		t.Fatal("accepted unexplained candidate bytes")
	}
	b.After["viewer.js"] = h
	raw, _ := json.Marshal(b)
	write("artifact", string(raw))
	if _, e := Load("artifact", Sum(raw)); e != nil {
		t.Fatal(e)
	}
	if _, e := Load("artifact", Sum(nil)); e == nil {
		t.Fatal("accepted wrong digest")
	}
	if _, e := Pack(base, sha); e == nil {
		t.Fatal("accepted dirty tree")
	}
	if e := os.Remove("artifact"); e != nil {
		t.Fatal(e)
	}
	g("update-ref", "refs/remotes/origin/main", base)
	if _, e := Pack(base, sha); e == nil {
		t.Fatal("accepted feature not on main")
	}
	write("server-go/file", "changed")
	g("add", "--all")
	g("commit", "-m", "backend")
	sha = g("rev-parse", "HEAD")
	g("update-ref", "refs/remotes/origin/main", sha)
	if _, e := Pack(base, sha); e == nil {
		t.Fatal("accepted backend changes")
	}
	if _, e := Pack(base, sha, base); e == nil {
		t.Fatal("accepted backend changes not present in the installed binary revision")
	}
	if same, e := Pack(base, sha, sha); e != nil || len(same.Files) != 2 || same.Files[0].Path != Static+"watch-video.js" || same.Files[1].Path != Stamp {
		t.Fatalf("already installed backend must not be copied in the watch bundle: %v %v", same, e)
	}
	for _, p := range []string{"src/server/static/../watch/viewer.js", "src/server/static/dryl-fleet-runtime-config.js", "/etc/hosts"} {
		b.Files[0].Path = p
		if b.Validate() == nil {
			t.Fatalf("accepted unsafe path %s", p)
		}
	}
	g("rm", Static+"favicon-light.svg")
	g("commit", "-m", "incomplete fixture")
	if _, err := gitManifest(g("rev-parse", "HEAD")); err == nil {
		t.Fatal("omitted icon referenced by document")
	}
}
