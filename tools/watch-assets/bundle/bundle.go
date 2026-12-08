// Package bundle packages only modified, existing watch entries from Git blobs.
package bundle

import (
	"bytes"
	"crypto/sha1" // Same cache-key algorithm as scripts/watch-build/assets.ts, not the integrity check.
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

const Stamp = "src/server/watch/watch-asset-version.ts"
const Static = "src/server/static/"
const digests = Static + "watch-bundle-digests.json"

var shaRE = regexp.MustCompile(`^[0-9a-f]{40}$`)
var nameRE = regexp.MustCompile(`^(viewer|watch|popout)(-[a-z0-9]+)*\.js$`)
var stampRE = regexp.MustCompile(`(?m)^export const WATCH_ASSET_VERSION = "([0-9]{14}-[a-f0-9]{10})";\r?$`)
var allowedSource = regexp.MustCompile(`^(src/server/watch/[^/]+\.ts|scripts/test-watch-[a-z0-9-]+\.ts|scripts/verify-watch/[^/]+\.ts|docs/[^/]+\.md|\.cursor/rules/debugging(-archive)?\.md)$`)

type File struct {
	Path     string
	Old, New []byte
}
type Bundle struct {
	Base, SHA, Version string
	Files              []File
	Before, After      Manifest
}

func Sum(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func git(args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Stderr = os.Stderr
	return cmd.Output()
}

func Pack(base, sha string, deployedBackend ...string) (*Bundle, error) {
	if !shaRE.MatchString(base) || !shaRE.MatchString(sha) || base == sha {
		return nil, fmt.Errorf("two distinct full SHAs required")
	}
	for _, ref := range []string{"HEAD", "refs/remotes/origin/main"} {
		got, err := git("rev-parse", ref)
		if err != nil || strings.TrimSpace(string(got)) != sha {
			return nil, fmt.Errorf("%s is not pinned main", ref)
		}
	}
	if status, err := git("status", "--porcelain"); err != nil || len(status) != 0 {
		return nil, fmt.Errorf("dirty checkout")
	}
	if _, err := git("merge-base", "--is-ancestor", base, sha); err != nil {
		return nil, err
	}
	// A Go release may already have shipped separately, ahead of the viewer.
	// Never include those files: compare their whole Git tree to the revision
	// reported by the production binary. Staging and promotion recheck the binary.
	backendOK := false
	if len(deployedBackend) == 1 && shaRE.MatchString(deployedBackend[0]) {
		if _, err := git("diff", "--quiet", sha, deployedBackend[0], "--", "server-go"); err != nil {
			return nil, fmt.Errorf("candidate backend differs from installed backend: %w", err)
		}
		backendOK = true
	} else if len(deployedBackend) != 0 {
		return nil, fmt.Errorf("expected a full deployed backend revision")
	}
	read := func(rev, path string) ([]byte, error) { return git("cat-file", "blob", rev+":"+path) }
	diff, err := git("diff", "--no-renames", "--name-only", "-z", base, sha)
	if err != nil {
		return nil, err
	}
	var b = &Bundle{Base: base, SHA: sha}
	changed := map[string]bool{}
	for _, p := range strings.Split(strings.TrimSuffix(string(diff), "\x00"), "\x00") {
		if backendOK && strings.HasPrefix(p, "server-go/") {
			continue
		}
		if !allowedSource.MatchString(p) && p != digests && !(strings.HasPrefix(p, Static) && nameRE.MatchString(strings.TrimPrefix(p, Static))) {
			return nil, fmt.Errorf("not a watch-only range: %q", p)
		}
		changed[p] = true
	}
	entries, err := read(sha, "scripts/watch_build_entries.txt")
	if err != nil {
		return nil, err
	}
	raw, err := read(sha, digests)
	if err != nil {
		return nil, err
	}
	var manifest struct{ Files map[string]string }
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, err
	}
	stampHash := sha1.New()
	for _, entry := range strings.Fields(string(entries)) {
		name := strings.TrimSuffix(entry, ".ts") + ".js"
		if !nameRE.MatchString(name) {
			return nil, fmt.Errorf("invalid watch entry %q", entry)
		}
		p := Static + name
		data, err := read(sha, p)
		if err != nil || Sum(data) != manifest.Files[p] {
			return nil, fmt.Errorf("bad Git digest for %s", p)
		}
		stampHash.Write([]byte(name))
		stampHash.Write(data)
		if changed[p] {
			old, err := read(base, p)
			if err != nil {
				return nil, err
			}
			b.Files = append(b.Files, File{p, old, data})
			delete(changed, p)
		}
	}
	for p := range changed {
		if strings.HasPrefix(p, Static) && p != digests {
			return nil, fmt.Errorf("unlisted generated asset %s", p)
		}
	}
	old, err := read(base, Stamp)
	if err != nil {
		return nil, err
	}
	newStamp, err := read(sha, Stamp)
	if err != nil {
		return nil, err
	}
	m := stampRE.FindSubmatch(newStamp)
	if len(b.Files) == 0 || len(m) != 2 || !changed[Stamp] || !changed[digests] || !strings.HasSuffix(string(m[1]), "-"+hex.EncodeToString(stampHash.Sum(nil))[:10]) {
		return nil, fmt.Errorf("require changed browser entries, digest manifest and matching new cache stamp")
	}
	b.Version = string(m[1])
	b.Files = append(b.Files, File{Stamp, old, newStamp})
	if b.Before, err = gitManifest(base); err != nil {
		return nil, err
	}
	if b.After, err = gitManifest(sha); err != nil {
		return nil, err
	}
	return b, b.Validate()
}

func (b *Bundle) Validate() error {
	if !shaRE.MatchString(b.SHA) || !shaRE.MatchString(b.Base) || b.SHA == b.Base || len(b.Files) < 2 || b.Files[len(b.Files)-1].Path != Stamp {
		return fmt.Errorf("invalid bundle identity")
	}
	seen := map[string]bool{}
	for _, f := range b.Files {
		if seen[f.Path] || len(f.Old) == 0 || len(f.New) == 0 || bytes.Equal(f.Old, f.New) {
			return fmt.Errorf("invalid change %s", f.Path)
		}
		seen[f.Path] = true
		if f.Path == Stamp {
			m := stampRE.FindSubmatch(f.New)
			if len(m) != 2 || string(m[1]) != b.Version || b.PriorVersion() == "" || b.PriorVersion() == b.Version {
				return fmt.Errorf("invalid stamp")
			}
		} else if !strings.HasPrefix(f.Path, Static) || !nameRE.MatchString(strings.TrimPrefix(f.Path, Static)) {
			return fmt.Errorf("invalid asset path: %q", f.Path)
		}
	}
	return b.validateImages()
}

// PriorVersion is read from the exact rollback preimage, not a later live response.
func (b *Bundle) PriorVersion() string {
	for _, f := range b.Files {
		if f.Path == Stamp {
			if m := stampRE.FindSubmatch(f.Old); len(m) == 2 {
				return string(m[1])
			}
		}
	}
	return ""
}

func Load(path, digest string) (*Bundle, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if Sum(raw) != digest {
		return nil, fmt.Errorf("artifact digest mismatch")
	}
	var b Bundle
	if err = json.Unmarshal(raw, &b); err != nil {
		return nil, err
	}
	return &b, b.Validate()
}
