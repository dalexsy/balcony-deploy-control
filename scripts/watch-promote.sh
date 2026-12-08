#!/usr/bin/env bash
set -euo pipefail
test "$(hostname)" = dryl-staging
test "$BALCONY_PUBLIC_URL" = https://balcony.dryl.io
timeout 8 bash -c 'true >/dev/tcp/192.168.178.79/22'
opts=(-o BatchMode=yes -o ConnectTimeout=8 -o ServerAliveInterval=10 -o ServerAliveCountMax=3)
prod=pi@192.168.178.79
# In particular, fail BEFORE transport if the manifest verifier still demands
# the retired Node unit. Never "fix" that by starting it or ignoring its exit.
bash control/scripts/post-activate-ship-verify.sh
[[ "$DIGEST" =~ ^[0-9a-f]{64}$ && "$BINARY" =~ ^[0-9a-f]{64}$ ]]
dir=$(ssh "${opts[@]}" "$prod" 'mktemp -d /home/pi/.watch-delivery.XXXXXXXX')
[[ "$dir" =~ ^/home/pi/\.watch-delivery\.[a-zA-Z0-9]+$ ]]
echo "Recovery directory=$dir digest=$DIGEST"
tool=$(sha256sum "$D/deliver" | cut -d' ' -f1)
scp "${opts[@]}" "$D/deliver" "$D/bundle.json" "$prod:$dir/"
coproc PROMOTION { ssh "${opts[@]}" "$prod" \
  "cd '$dir' && echo '$tool  deliver' | sha256sum --status -c - && chmod 700 deliver && exec flock -n /home/pi/.watch-assets.lock ./deliver promote bundle.json '$DIGEST' '$BINARY'"; }
pid=$PROMOTION_PID
exec {command_fd}>&"${PROMOTION[1]}" {reply_fd}<&"${PROMOTION[0]}"
# Close the original writer too: EOF is the remote rollback signal.
writer=${PROMOTION[1]}
exec {writer}>&-
pending() {
  exec {command_fd}>&-
  if ! wait "$pid"; then echo "Promotion did not commit; recovery: $dir" >&2; fi
}
trap pending EXIT
read -r -t 200 ready <&"$reply_fd"
test "$ready" = "READY $DIGEST"
bash control/scripts/watch-proof.sh
bash control/scripts/post-activate-ship-verify.sh
printf 'ACCEPT %s\n' "$DIGEST" >&"$command_fd"
exec {command_fd}>&-
trap - EXIT
wait "$pid"
echo "Promoted staged watch asset digest=$DIGEST sha=$SHA; Go remains $REVISION"
