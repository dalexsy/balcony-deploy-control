#!/usr/bin/env bash
set -euo pipefail
test -z "${WATCH_PROBE_BUNDLES:-}"
# Bound cold startup before the uninterrupted Go identity/fragment sample.
deadline=$((SECONDS+120))
while ! curl -fsS --max-time 4 "$BALCONY_PUBLIC_URL/api/health?t=$SECONDS" | grep -q '"ok":true'; do
  if (( SECONDS >= deadline )); then echo 'Go stream did not warm up' >&2; exit 1; fi
  sleep 2
done
"$D/deliver" origin "$D/bundle.json" "$DIGEST" "$REVISION" "$BALCONY_PUBLIC_URL"
"$D/deliver" verify-versions "$D/bundle.json" "$DIGEST" "$BALCONY_PUBLIC_URL"
umask 077
export WATCH_SCREENSHOT_DIR="$HOME/.local/state/balcony-watch-delivery/$GITHUB_RUN_ID-$GITHUB_RUN_ATTEMPT/${BALCONY_PUBLIC_URL##*/}"
cd balcony-log
npm run verify:screen-fps
"$D/node_modules/.bin/tsx" scripts/verify-watch/stale-playhead.ts
WATCH_PROBE_SLOW_REFILL=1 "$D/node_modules/.bin/tsx" scripts/verify-watch/stale-playhead.ts
