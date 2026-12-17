#!/bin/bash
# The host job's cases of a host with no DNS token, as root after the first setup, which runs
# with none as a new host's first boot. Usage: caddy-off-checks.sh LOG SEALED. LOG is that setup's
# output. SEALED is the token that e2e/host/dnstoken sealed, which takes its place last, as a run under
# the secrets puts it. So the second setup starts Caddy.
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

log=$1
sealed=$2
store=/etc/credstore.encrypted

says_why() { grep -F 'service/caddy: off on this machine' "$log" | grep -qF "$store/ws-dns-token"; }
off() {
    [ "$(systemctl show -P ActiveState caddy.service)" = inactive ] &&
        [ "$(systemctl show -P UnitFileState caddy.service)" = disabled ] && ! ss -Hlntup | grep -qF '"caddy"'
}

must "the first setup says that Caddy is off for lack of a token" says_why
must "Caddy is stopped, off the boot and on no port" off
install -d -m 700 "$store"
install -m 600 "$sealed" "$store/ws-dns-token"
