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
"$D/deliver" stage "$D/bundle.json" "$DIGEST" "$D/root"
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
env -i PATH=/usr/bin:/bin HOME="$D" DRYL_ENV=staging FRAME_ACCESS_SECRET="$(openssl rand -hex 32)" \
  "$D/balcony-watch" -root "$D/root" -source "$source" -camera "$camera" \
  -listen 127.0.0.1:3838 -media-dir "$D/media" -hls-dir "$D/hls" &
server=$!
# Staging's resolver need not serve its own TLS name. Give only this process
# tree a hosts mapping. No system hosts/DNS changes or TLS exceptions.
cp /etc/hosts "$D/hosts"
echo '127.0.0.1 balcony.staging.dryl.io' >> "$D/hosts"
export BALCONY_PUBLIC_URL=https://balcony.staging.dryl.io
unshare --user --map-root-user --mount --propagation private bash -ec '
  mount --bind "$D/hosts" /etc/hosts
  bash control/scripts/watch-proof.sh
'
kill -0 "$server"
