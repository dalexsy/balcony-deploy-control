#!/usr/bin/env bash
set -euo pipefail

artifact="${1:?artifact tarball}"
digest="${2:?sha256 digest}"
sha="${3:?commit sha}"
asset="${4:?watch asset version}"
mode="${5:-restart}"
expected_host="${STAGING_HOSTNAME:-dryl-staging}"
target="/home/pi/balcony-log"

test "$(hostname)" = "$expected_host"
test -f "${target}/.env"
grep -qE '^DRYL_ENV=staging($|[^A-Za-z0-9_])' "${target}/.env"
echo "${digest}  ${artifact}" | sha256sum -c -
tar -C "$target" -xzf "$artifact"
# Artifact merges src/server only; retired modules must not survive on disk.
rm -f "${target}/src/server/prompter.ts" \
  "${target}/src/server/prompter-helpers.ts" \
  "${target}/src/server/prompter-shell.ts" \
  "${target}/src/server/prompter-vlc.ts"
check="${target}/tools/activation-check"
test -x "$check"
test "$("$check" field commitSha "${target}/build-manifest.json")" = "$sha"

sudo -n mkdir -p /var/lib/balcony
sudo -n chown pi:pi /var/lib/balcony

# Cafe's H.264 TCP output has one reliable consumer. Keep the staging remux
# alive only for this candidate gate; a persistent second pull tears production.
cleanup_staging_camera_pull() {
  sudo -n systemctl stop balcony-log || true
}
trap cleanup_staging_camera_pull EXIT

# The process must load the candidate stamp, including a static candidate.
sudo -n systemctl restart balcony-log

export STAGING_MODE="$mode"
# Static SPA: identity+boot only (30s). Restart: remux gate (90s).
hold_s=90
deadline_s=360
if [[ "$mode" == "static" ]]; then
  hold_s=30
  deadline_s=180
fi

deadline=$((SECONDS + deadline_s))
healthy_since=-1
while (( SECONDS < deadline )); do
  active="$(systemctl is-active balcony-log 2>/dev/null || true)"
  health="$(curl -fsS --max-time 2 http://127.0.0.1:3838/api/health || true)"
  manifest="$(curl -fsS --max-time 2 http://127.0.0.1:3838/api/build-manifest || true)"
  ready="$(HEALTH="$health" MANIFEST="$manifest" "$check" staging "$sha" "$asset" 2>/dev/null || echo 0)"
  if [[ "$active" == "active" && "$ready" == "1" ]]; then
    if (( healthy_since < 0 )); then healthy_since=$SECONDS; fi
    if (( SECONDS - healthy_since >= hold_s )); then
      echo "[ok] staging sustained candidate for ${hold_s}s sha=${sha} asset=${asset} mode=${mode}"
      exit 0
    fi
  else
    healthy_since=-1
  fi
  sleep 2
done

echo "[fail] staging did not serve candidate sha=${sha} asset=${asset} mode=${mode}" >&2
systemctl status balcony-log --no-pager >&2 || true
journalctl -u balcony-log -n 50 --no-pager >&2 || true
exit 1
