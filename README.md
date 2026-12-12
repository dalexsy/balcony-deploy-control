# balcony-deploy-control

Control workflows for Balcony delivery and fleet checks.

## Manual watch promotion: trust boundary

Only a manual dispatch on `dalexsy/balcony-deploy-control` `refs/heads/main`
runs [watch asset delivery](docs/watch-assets.md). A push or PR in the private
app repo is not a dispatch. The privileged components here are the control
repository's reviewed workflow, its dispatch permissions, and its self-hosted
staging control runner: the runner has read keys for source, agent SSO for
proof, and existing SSH access to the production service account.

The workflow checks the pinned app main revision, stages the digest on Go,
then uses the runner's SSH transport to promote that same digest. The digest
binds the bytes; it does not authorize an operator. This path does **not**
request an OIDC token, call an OIDC deployment endpoint, or grant production
credentials to an app-repository workflow.

## Separate OIDC endpoint contract

For an app-caller promotion using an OIDC endpoint, production must
independently validate these claims:

- `repository = dalexsy/balcony-log`
- `ref = refs/heads/main`
- `aud = dryl-balcony-deploy`
- `job_workflow_ref` identifies this workflow at an allowlisted immutable SHA
- `run_id` and `run_attempt` have not been used before

That endpoint must reject missing, stale, replayed, or mismatched evidence.
An SSH key or local marker is not a substitute for its OIDC checks.

## Production delivery (operator)

For a watch-browser-only change on the Go service, use the separate
[manual watch asset promotion](docs/watch-assets.md). It neither builds
Angular libraries nor starts a Node service.

Legacy full-application manual workflow (not the Go watch-only path):

```bash
gh workflow run unattended-balcony-delivery --repo dalexsy/balcony-deploy-control
```

Workflow: `.github/workflows/unattended-balcony-delivery.yml` — builds a digest-checked
tarball, runs `scripts/activate-production.sh` on the staging control runner, then
fail-closed manifest `shipVerify` via `scripts/post-activate-ship-verify.sh`.
`directory/scripts/pi-deploy-dryl-site.py` refuses balcony / `exclusiveHardwareResource` sites.

The full-application workflow builds the Go `tools/activation` checks into the
artifact. Staging must activate that artifact and report the candidate commit and
live asset version before production runs. `restart` requires fresh remux
fragments and post-activate `shipVerify`. `static` (SPA/UI-only) uses
identity+boot gates only — cafe is a single consumer and is often off-LAN, so
remux shipVerify is skipped for that mode. Neither mode has an environment
switch to skip activation itself. The activation scripts and CI size check do
not invoke Python. Legacy heal workflows are separate from this path.

**Release order (Balcony invitations and watch):** `unattended-balcony-delivery`
stages `@dryl/ui` from tracked TS/SCSS via `activation-check prepare-ui-dist`
(no ng-packagr or library JS bundles), patches `dom.iterable` into the ephemeral
`balcony-log` `tsconfig.json` for source AOT (`patch-ui-source-tsconfig`), then
ships the Angular SPA and viewer templates. It does **not** replace the Go binary.
If `server-go/` changed, first use `fleetctl release-go --app watch` for the
reviewed main revision, staging then production, against the coherent installed
frontend. If managed watch assets or their stamp changed, use the separate
[watch-only promotion](docs/watch-assets.md) for a supported watch-only range.
Finally ship the Angular and template artifact. A pinned SHA forces a restart
and cold playback verification, so the matching Go binary must already be live.

Run `go test -C tools/activation ./...` on a Linux runner for JSON validation and
entrypoint integration tests. The entrypoint tests exercise remote activation
failure, verification failure, and success for both deployment modes with
isolated test transports; they do not count as a live deployment certificate.
