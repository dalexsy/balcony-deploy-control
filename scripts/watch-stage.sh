#!/usr/bin/env bash
# Glue for the manual watch-assets workflow; no persistent staging unit.
set -euo pipefail
umask 077
test "$(hostname)" = dryl-staging
grep -q '^DRYL_ENV=staging$' /home/pi/balcony-log/.env
timeout 8 bash -c 'true >/dev/tcp/192.168.178.79/22'
prod=pi@192.168.178.79
opts=(-o BatchMode=yes -o ConnectTimeout=8)
scp "${opts[@]}" "$prod:/opt/balcony-watch/current/balcony-watch" "$D/balcony-watch"
chmod 700 "$D/balcony-watch"
binary=$(sha256sum "$D/balcony-watch" | cut -d' ' -f1)
revision=$("$D/balcony-watch" -version 2>&1 | awk '{print $NF}')
[[ "$revision" =~ ^[0-9a-f]{40}$ ]]
git -C balcony-log diff --quiet "$revision" "$SHA" -- server-go
export DIGEST
DIGEST=$(cd balcony-log && "$D/deliver" pack "$BASE" "$SHA" "$D/bundle.json" "$revision")
echo "DIGEST=$DIGEST" >> "$GITHUB_ENV"
echo "watch SHA=$SHA base=$BASE artifact-sha256=$DIGEST"
echo "BINARY=$binary" >> "$GITHUB_ENV"
echo "REVISION=$revision" >> "$GITHUB_ENV"
export REVISION=$revision
mkdir -p "$D/root" "$D/media"
# Copy only known runtime inputs, including installed staging appearance,
# never its .env, log data, installed packages, or service configuration.
git -C balcony-log ls-tree -r --name-only "$BASE" -- \
  src/server/static src/server/live/cafe-stream-preset.json src/server/watch/templates \
  src/server/routes/watch-html-head.ts src/server/watch/watch-asset-version.ts > "$D/paths"
if grep -E '\.mjs$' "$D/paths"; then exit 1; fi
tar -C /home/pi/balcony-log --no-recursion -cf - -T "$D/paths" | tar -C "$D/root" -xf -
"$D/fixture" > "$D/endpoints" &
fixture=$!
server=
cleanup() {
  if [[ -n "$server" ]]; then kill "$server" 2>/dev/null || :; wait "$server" || :; fi
  kill "$fixture" 2>/dev/null || :; wait "$fixture" || :
}
trap cleanup EXIT
for ((i=0;i<50;i++)); do [[ -s "$D/endpoints" ]] && break; sleep .1; done
read -r source camera < "$D/endpoints"
key=$(openssl rand -hex 32)
# Private fixture only: staging nginx auth talks to a dryl-auth that rejects
# production SSO cookies, so prove on loopback with the fixture identity.
start() {
  env -i PATH=/usr/bin:/bin HOME="$D" DRYL_ENV=staging FRAME_ACCESS_SECRET="$key" \
    "$D/balcony-watch" -root "$D/root" -source "$source" -camera "$camera" \
    -identity "$camera" -listen 127.0.0.1:3838 -media-dir "$D/media" -hls-dir "$D/hls" &
  server=$!
}
stop() { kill "$server"; wait "$server"; server=; }
# Exercise the same three transitions as a real release with rollback, in
# one private root: old HTML + old assets, promoted viewer, then old again.
start
"$D/deliver" verify-restored "$D/bundle.json" "$DIGEST" "$revision"
stop
"$D/deliver" stage "$D/bundle.json" "$DIGEST" "$D/root"
start
export BALCONY_PUBLIC_URL=http://127.0.0.1:3838
# Bound cold startup before the uninterrupted Go identity/fragment sample.
deadline=$((SECONDS+120))
while ! curl -fsS --max-time 4 "$BALCONY_PUBLIC_URL/api/health?t=$SECONDS" | grep -q '"ok":true'; do
  if (( SECONDS >= deadline )); then echo 'private fixture did not warm up' >&2; exit 1; fi
  sleep 2
done
"$D/deliver" origin "$D/bundle.json" "$DIGEST" "$REVISION" "$BALCONY_PUBLIC_URL"
"$D/deliver" verify-versions "$D/bundle.json" "$DIGEST" "$BALCONY_PUBLIC_URL"
kill -0 "$server"
stop
"$D/deliver" stage-restore "$D/bundle.json" "$DIGEST" "$D/root"
start
"$D/deliver" verify-restored "$D/bundle.json" "$DIGEST" "$revision"
"$D/deliver" verify-versions "$D/bundle.json" "$DIGEST" http://127.0.0.1:3838
