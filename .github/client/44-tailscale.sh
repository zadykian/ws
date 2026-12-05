#!/bin/bash
# mise bootstrap (28-bootstrap.sh) installed Tailscale's app as a mise cask. The runner has no
# approved system extension and no login. So the unit state/tailscale is off there, by the fact
# .VM, and the facts read no status. The app's command line gives no answer there. So ws must end
# its run at the deadline. With none, the first run of ws unit held the job to its end.

set -eo pipefail
# shellcheck source=.github/client-mise.sh
. .github/client-mise.sh

app=/Applications/Tailscale.app
fail=0
error() {
    echo "::error::$*"
    fail=1
}

[ -d "$app" ] || error "mise bootstrap installed no $app"
client_cask tailscale-app || error "mise's packages status names no cask tailscale-app that mise manages"
[ -x "$app/Contents/MacOS/Tailscale" ] || error "$app has no executable Contents/MacOS/Tailscale"
out=$(cd /opt/ws && ws unit read state/tailscale 2>&1) || true
printf '%s\n' "$out" | grep -qF 'off on this machine' || {
    printf '%s\n' "$out"
    error 'ws unit read did not say that state/tailscale is off on this machine'
}
start=$SECONDS
out=$(ws macos tailscale set --check 2>&1) && error 'ws macos tailscale set --check passes with no login'
printf '%s\n' "$out"
took=$((SECONDS - start))
[ "$took" -lt 20 ] || error "ws macos tailscale set --check took $took seconds, past its deadline"
exit "$fail"
