#!/bin/bash
# The host job's cases of the names service, as root on the host after the slot's cases. The runner
# is slot 2, its bridge 10.100.0.1/24, so the slot address is 10.99.2.1
# (ubuntu/roles/names/README.md#the-address).
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

at=10.99.2.1

# names_answer runs the check of the host's answers. Where it fails it prints the service and its
# link, as dnsmasq that waits for its address logs nothing.
names_answer() {
    /usr/local/bin/ws ubuntu host names check && return
    systemctl status --no-pager ws-names.service || true
    ip -4 -br addr show dev ws-names || true
    return 1
}
# on_dummy holds where the slot address sits on the link ws-names and no other.
on_dummy() { [ "$(ip -4 -o addr show to "$at/32" | awk '{ print $2 }')" = ws-names ]; }
# dns_rule holds where one rule of ufw lets DNS in on tailscale0, and to the slot address.
dns_rule() {
    local rules
    rules=$(ufw show added | grep -E 'in on tailscale0 .*port 53( |$)') || return 1
    [ "$(wc -l <<<"$rules")" = 1 ] && grep -qF "in on tailscale0 to $at port 53 " <<<"$rules"
}
# tcp53 FROM... opens TCP 53 at the slot address within 5 seconds, by the command FROM.
tcp53() { "$@" timeout 5 bash -c "exec 3<>/dev/tcp/$at/53"; }
# main_refused holds where main reaches the host but not its names.
main_refused() { incus exec main -- true && ! tcp53 incus exec main --; }

must "the host answers its names on the slot address" names_answer
must "the slot address sits on the dummy link ws-names" on_dummy
must "ufw lets DNS in from the tailnet to the slot address alone" dns_rule
must "the host reaches TCP 53 at the slot address" tcp53
must "main does not reach TCP 53 at the slot address" main_refused
