#!/usr/bin/env bash
set -euo pipefail

artifact="${1:?artifact tarball}"
digest="${2:?sha256 digest}"
sha="${3:?commit sha}"
mode="${4:-restart}"
prod="${PROD_HOST:-192.168.178.79}"

run_post_activate_ship_verify() {
  echo "[activate] post-activate manifest shipVerify (OIDC fail-closed)"
  local script_dir
  script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
  bash "${script_dir}/post-activate-ship-verify.sh"
}

[[ "$sha" =~ ^[0-9a-f]{40}$ ]]
[[ "$digest" =~ ^[0-9a-f]{64}$ ]]
[[ "$mode" == "static" || "$mode" == "restart" ]]

echo "${digest}  ${artifact}" | sha256sum -c -
scp -o BatchMode=yes -o ConnectTimeout=8 \
  "$artifact" "pi@${prod}:/tmp/balcony-activate.tar.gz"
ssh -o BatchMode=yes -o ConnectTimeout=8 "pi@${prod}" \
  "DIGEST=${digest} SHA=${sha} MODE=${mode} bash -s" <<'REMOTE'
set -euo pipefail
echo "${DIGEST}  /tmp/balcony-activate.tar.gz" | sha256sum -c -
mkdir -p /home/pi/balcony-log
tar -C /home/pi/balcony-log -xzf /tmp/balcony-activate.tar.gz
rm -f /home/pi/balcony-log/src/server/prompter.ts \
  /home/pi/balcony-log/src/server/prompter-helpers.ts \
  /home/pi/balcony-log/src/server/prompter-shell.ts \
  /home/pi/balcony-log/src/server/prompter-vlc.ts
check=/home/pi/balcony-log/tools/activation-check
test -x "$check"
test "$("$check" field commitSha /home/pi/balcony-log/build-manifest.json)" = "$SHA"

WATCH_UNIT=balcony-watch
if [[ "${MODE}" == "static" ]]; then
  echo "[info] static activate — restarting ${WATCH_UNIT} to load watch assets"
  sudo -n systemctl restart "${WATCH_UNIT}"
elif [[ "${MODE}" == "restart" ]]; then
  sudo -n systemctl restart "${WATCH_UNIT}"
fi

deadline=$((SECONDS + 45))
while (( SECONDS < deadline )); do
  active="$(systemctl is-active "${WATCH_UNIT}" 2>/dev/null || true)"
  status="$(curl --silent --output /dev/null --write-out '%{http_code}' \
    --max-time 2 http://127.0.0.1:3838/api/health || true)"
  if [[ "$active" == "active" && "$status" == "200" ]]; then
    break
  fi
  sleep 1
done
if [[ "${active:-}" != "active" || "${status:-}" != "200" ]]; then
  echo "[fail] ${WATCH_UNIT} did not become ready after activation" >&2
  systemctl status "${WATCH_UNIT}" --no-pager >&2 || true
  journalctl -u "${WATCH_UNIT}" -n 50 --no-pager >&2 || true
  exit 1
fi

manifest_sha="$("$check" field commitSha /home/pi/balcony-log/build-manifest.json)"
if [[ "$manifest_sha" != "$SHA" ]]; then
  echo "[fail] build-manifest commitSha (${manifest_sha:-missing}) != ${SHA}" >&2
  exit 1
fi

if [[ "${MODE}" != "static" ]]; then
  health_sha="$(curl -fsS --max-time 2 http://127.0.0.1:3838/api/health \
    | "$check" field appBuildVersion || true)"
  if [[ -z "$health_sha" || "$health_sha" != "$SHA" ]]; then
    echo "[fail] health appBuildVersion (${health_sha:-missing}) != activate SHA ${SHA}" >&2
    exit 1
  fi
fi

if [[ "${MODE}" == "static" ]]; then
  disk_asset="$("$check" field watchAssetVersion /home/pi/balcony-log/build-manifest.json)"
  live_asset="$(curl -fsS --max-time 2 http://127.0.0.1:3838/api/health \
    | "$check" field watchAssetVersion || true)"
  # Go embeds watchAssetVersion; SPA-only tar does not replace the binary.
  # Mismatch is expected until release-go — warn, do not fail static.
  if [[ -n "$disk_asset" && -n "$live_asset" && "$disk_asset" != "$live_asset" ]]; then
    echo "[info] static activate — watchAssetVersion process=${live_asset} disk=${disk_asset} (Go binary unchanged; OK for SPA)"
  fi
  spa="/home/pi/balcony-log/dist/balcony-log/browser/dryl-build-version.json"
  if [[ -f "$spa" ]]; then
    spa_sha="$("$check" field sha "$spa" || true)"
    if [[ -n "$spa_sha" && "$spa_sha" != "$SHA" ]]; then
      echo "[fail] SPA dryl-build-version sha (${spa_sha}) != activate SHA ${SHA}" >&2
      exit 1
    fi
  fi
  echo "[ok] static activate — SPA/files on disk sha=${SHA}${live_asset:+, live watchAsset=${live_asset}}"
  # SPA/static: do not require cafe remux (single consumer; often off-LAN).
  exit 0
fi

need_consecutive=3
consecutive_ok=0
deadline=$((SECONDS + 180))
while (( SECONDS < deadline )); do
  sample="$(curl -fsS --max-time 2 http://127.0.0.1:3838/api/live/status \
    | "$check" stream 2>/dev/null || echo wait)"
  if [[ "$sample" == "ok" ]]; then
    consecutive_ok=$((consecutive_ok + 1))
    if [[ "$consecutive_ok" -ge "$need_consecutive" ]]; then
      echo "[ok] ${WATCH_UNIT} active, healthy, remux producing (tier-C loopback gate — HLS fragments)"
      exit 0
    fi
  else
    consecutive_ok=0
  fi
  sleep 2
done

echo "[fail] ${WATCH_UNIT} remux did not pass sustained tier-C loopback gate after activation" >&2
systemctl status "${WATCH_UNIT}" --no-pager >&2 || true
journalctl -u "${WATCH_UNIT}" -n 50 --no-pager >&2 || true
exit 1
REMOTE

# Files-only static activate skips remux shipVerify (cafe often off-LAN).
if [[ "$mode" != "static" ]]; then
  run_post_activate_ship_verify
else
  echo "[activate] static mode — skipped post-activate remux shipVerify"
fi
