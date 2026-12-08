#!/usr/bin/env bash
# esbuild includes the resolved module path in generated JS. Use real files
# two levels above the candidate, not an app-local install or symlink.
set -euo pipefail
test "$(pwd -P)" = "$D/repos/balcony-log"
test -f ../dryl/ui/projects/dryl/ui/src/lib/utils/scroll-friendly-range.ts
test ! -e node_modules && test ! -e ../node_modules && test ! -e "$D/node_modules"
specs=$("$D/deliver" dependencies package-lock.json)
mapfile -t packages <<< "$specs"
printf '{"private":true}\n' > "$D/package.json"
npm install --prefix "$D" --ignore-scripts --no-save --no-audit --no-fund "${packages[@]}"
export PATH="$D/node_modules/.bin:$PATH" npm_config_offline=true
test -f ../../node_modules/hls.js/dist/hls.mjs
test -x ../../node_modules/.bin/playwright-core
npm run typecheck:watch
for test in watch-human-presence watch-viewer-return watch-frame-dedupe watch-weather-retry; do npm run "test:$test"; done
for test in live-chrome-paint live-lag stale-window native-recovery; do tsx "scripts/test-watch-$test.ts"; done
npm run lint:watch-static
test -f scripts/verify-watch/stale-playhead.ts
test -z "$(git status --porcelain)"
