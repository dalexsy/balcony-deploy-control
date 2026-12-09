#!/usr/bin/env bash
set -euo pipefail
# Run on the deploy runner after activate-production.sh succeeds (OIDC path).
# Native Go shipVerify — no python3 / paramiko on the runner success path.

repos_root_has_ship_verify_siblings() {
  local candidate="$1"
  [[ -n "$candidate" ]] || return 1
  [[ -f "${candidate}/directory/scripts/dryl-static-sites.json" ]] \
    && [[ -f "${candidate}/directory/tools/fleetctl/main.go" ]] \
    && [[ -f "${candidate}/balcony-log/package.json" ]]
}

resolve_repos_root() {
  local candidate
  for candidate in \
    "${REPOS_ROOT:-}" \
    "${GITHUB_WORKSPACE:-}" \
    "$(cd "$(dirname "$0")/../.." && pwd)" \
    "${HOME}/Repos"; do
    if repos_root_has_ship_verify_siblings "$candidate"; then
      printf '%s\n' "$candidate"
      return 0
    fi
  done
  echo "[fail] shipVerify REPOS_ROOT: need balcony-log + directory siblings (set REPOS_ROOT or check out both under GITHUB_WORKSPACE)" >&2
  return 1
}

root="$(resolve_repos_root)"
export REPOS_ROOT="$root"

for envfile in \
  "${root}/directory/data/local.env" \
  "${HOME}/Repos/directory/data/local.env"; do
  if [[ -f "$envfile" ]]; then
    set -a
    # shellcheck disable=SC1090
    source "$envfile"
    set +a
    break
  fi
done

export AGENT_DRYL_USER="${AGENT_DRYL_USER:-agent}"
export AGENT_DRYL_PASS="${AGENT_DRYL_PASS:-${DRYL_PASS:-}}"
if [[ -z "${AGENT_DRYL_PASS}" ]]; then
  echo "[fail] shipVerify needs AGENT_DRYL_PASS or DRYL_PASS in runner env" >&2
  exit 1
fi
if ! command -v go >/dev/null 2>&1; then
  echo "[fail] go required for native manifest shipVerify (fleetctl ship-verify)" >&2
  exit 1
fi
# fleetctl only honors PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH (not BROWSERS_PATH).
# Prefer the distro Chromium: Playwright's ARM builds lack H.264 MSE codecs.
if [[ -z "${PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH:-}" ]]; then
  for chrome in \
    /usr/bin/chromium /usr/bin/chromium-browser \
    "${PLAYWRIGHT_BROWSERS_PATH:-}/chromium-"*/chrome-linux/chrome \
    "${HOME}/.cache/ms-playwright/chromium-"*/chrome-linux/chrome; do
    if [[ -x "$chrome" ]]; then
      export PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH="$chrome"
      break
    fi
  done
fi
if [[ -z "${PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH:-}" || ! -x "${PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH}" ]]; then
  echo "[fail] shipVerify needs a Chromium with H.264 (install distro chromium or set PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH)" >&2
  exit 1
fi
echo "[shipVerify] chromium=$PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH"
go run -C "${root}/directory/tools/fleetctl" . ship-verify balcony --directory "${root}/directory" --repos-root "$root"
