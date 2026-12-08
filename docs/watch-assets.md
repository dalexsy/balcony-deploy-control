# Manual Go watch asset delivery

Inputs: the full SHA of pushed `balcony-log` main and its pre-fix base. The
range must be watch-only: tests, docs, watch browser TypeScript, its existing
generated JS entries, digest manifest and stamp. A Go change already delivered
separately is excluded only when the entire candidate `server-go` tree matches
the revision of the binary copied from production. No backend, template, Angular
or dependency change is installed by this workflow. The digest manifest is build evidence, not
a replacement for live files. Production keeps its independent Go revision.

```
gh workflow run watch-assets.yml --repo dalexsy/balcony-deploy-control --ref main -f sha=<main-SHA> -f base=<pre-fix-SHA>
```

The staging control runner checks the source/compiled watch suite and makes
one SHA-256-addressed bundle from Git blobs (both byte images). On `.80`, a
private fixture supplies H.264 and camera settings to a temporary copy of the
running production Go executable. Only the test process sees the temporary
frame key, HLS and media paths. Staging nginx, its TLS name and real local
identity service are used. No Node service is started; no camera is contacted.
The isolated staging service first starts on the base assets, restarts on the
candidate for browser tests, then restores the base and proves fresh HLS and
the original bytes again. All three transitions use the same staged executable.
The run-private build tree places locked third-party modules at
`../../node_modules` relative to the app (esbuild records that path in the
JS), the pinned dryl type helper in its sibling checkout, and the app's root
`tsconfig.json` in place. No first-party npm package is installed or built.
The job removes its private checkouts, browser, fixture and dependency files
on success or failure.

Promotion requires the staging origin to deny anonymous live status and,
over SSO, return H.264 stream mode, matching Go and watch versions, and fresh
advancing fMP4 fragments on `/api/live/status`. It also requires fresh Go health,
exact versioned HTTP asset hashes, authenticated screen FPS and the stale-tab
regression. It also requires a working production manifest `ship-verify`
**before writing** and after restarting `balcony-watch`. Legacy versions of
that verifier require `balcony-log.service`; fix that in Directory, never start
the old unit or skip the gate. A failed baseline means no production writes.
Screenshots remain private under `~/.local/state/balcony-watch-delivery/` on
the staging control runner, grouped by run, attempt and origin; neither the
private app bundle nor household images are uploaded to the public control repo.

Only existing regular files matching the reviewed preimages can be replaced;
the stamp is last. A mismatched file aborts the transaction. An unsuccessful
public proof or closed SSH session restores the preimages and restarts the
same service. Rollback then verifies the **old** loaded stamp, actual served
preimage hashes and fresh advancing HLS at Go loopback, without trusting edge
caches or a successful restart exit code. The production transaction directory printed in the run log
holds the artifact and helper for recovery (including after a host crash).
From the staging control runner, `ssh pi@192.168.178.79` and run, in that
directory, `flock -n ~/.watch-assets.lock ./deliver rollback bundle.json <logged-sha256>`; it will not
overwrite a third version of any file. Recheck public playback after recovery.

## Immutable watch releases

First ship the compatible Go reader through its **binary-only** staging and
production path (see `server-go/WATCH-ASSETS.md` in the app). With no store,
the reader starts on the coherent installed base. Do not create an empty store.

The watch artifact carries complete SHA-256 manifests from the base and target
Git trees. These cover every reader-managed JS, stylesheet, CSS map and icon,
including unchanged files. Only changed JS and the stamp need payload bytes.
Unversioned resources (including the public manifest and its Android icons)
stay in place; no runtime config, `.env`, or unrelated flat asset is archived.

On stage and promote, `install.Apply` locks the root, checks the installed base,
constructs private flat images, and reads back both images against the Git
manifests. It syncs and renames the entire pair to `<root>/watch-asset-releases`
before the first flat replacement. Its two direct children are named for their
stamps. Neither activation nor rollback edits an image. With the verified pair
present, the same artifact can finish an interrupted apply or restore; a third
file value, missing/extra managed name or damaged image blocks both operations.
An initial run cannot adopt already mixed flat files. The external production
lock still spans transition, restart and public proof.

**Next release:** a different retained pair blocks publication by design. Only
when deliberately ending support for its older tabs, verify the current active
stamp and complete flat base for the next artifact. Under the same host release
lock with no install/restart in flight, rename the *whole* retained directory
to a fresh private sibling outside the public tree on the same filesystem.
Keep that archive and `<root>/.watch-stamp-bindings` (one private manifest
digest per used stamp). Never empty the live directory, edit an image, remove
the bindings, or reuse a stamp for different contents. The running reader
retains its loaded images; a restart before the next pair is published serves
only the coherent base. The next publication proceeds as a first install. Do
not use an older artifact to roll back across a deliberately retired pair.

For private interoperability testing without a delivery, set `WATCH_ASSET_TEST_APP`
to an absolute, clean, pushed app main checkout that includes `server-go/`, and
`WATCH_ASSET_TEST_BASE` to the full pre-fix SHA. Run `go test -C tools/watch-assets
-count=1 -v ./interop`. It compiles the app's actual reader, checks both URL forms
against Git-derived hashes through bootstrap, activation and rollback, and
uses only disposable files and in-process HTTP. No service or CDN is contacted.
