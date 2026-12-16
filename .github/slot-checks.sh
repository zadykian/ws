#!/bin/bash
# The host job's cases of the host's slot, as root on the host after main's cloud-init
# (ubuntu/roles/incus/README.md#the-hosts-slot). The last asks what the tailnet reaches by
# the host's names.
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

must "main's NIC holds its address in slot 2, and no route" \
    bash -c "[ \"\$(incus config device get main eth0 ipv4.address)\" = 10.99.2.10 ] &&
    [ -z \"\$(incus config device get main eth0 ipv4.routes)\" ]"
must "main's eth0 holds that address alone" \
    bash -c "[ \"\$(incus exec main -- ip -4 -o addr show dev eth0 | awk '{ print \$4 }')\" = 10.99.2.10/24 ]"
# incus_drops RULE... holds where the chain of main's frames drops by each match. nft prints a rule
# with no ether type that its match implies.
incus_drops() {
    local chain rule
    chain=$(nft list chain bridge incus in.main.eth0) || return
    for rule in "$@"; do
        grep -qF "iifname \"ws-main\" $rule drop" <<<"$chain" || return
    done
}
must "Incus lets main send from its address alone" incus_drops "ip saddr != 10.99.2.10" "arp saddr ip != 10.99.2.10"
must "Incus drops main's IPv6" incus_drops "ether type ip6"
must "the host names main by its address in slot 2" \
    bash -c "getent hosts main.\$(cat /etc/hostname) | grep -q '^10.99.2.10 '"
must "Caddy serves main's port to the tailnet alone" "$(dirname "$0")/caddy-checks.sh"
