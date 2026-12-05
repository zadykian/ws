#!/bin/bash
# mise bootstrap (28-bootstrap.sh) installed Tailscale's app as a mise cask. The runner has no
# approved system extension and no login, so no case runs the app's command line.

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
exit "$fail"
