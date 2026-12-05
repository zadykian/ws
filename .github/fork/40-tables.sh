#!/bin/bash
# The fork cases of the host's tables. ci runs a fork by fork run, and the host checks its port,
# ws-fN. owned4 and the service's file hold its address and port, and vpn4 does not, as ci takes no
# VPN. A ping passes from its address alone, and a reload of the table keeps it. A reload of the
# service gives the fork ci's ACLs again. A stop that Incus makes takes it out. A trap removes it.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

# holds and lacks ELEMENT FAMILY TABLE SET: whether the set in force holds the element. A failed
# list fails both, so neither passes on a set that is gone.
holds() {
    local s
    s=$(nft list set "${@:2}") && grep -qwF -- "$1" <<<"$s"
}
lacks() {
    local s
    s=$(nft list set "${@:2}") && ! grep -qwF -- "$1" <<<"$s"
}
# waits runs the command each second until it passes, for at most 30 seconds.
waits() {
    for _ in $(seq 30); do
        "$@" && return 0
        sleep 1
    done
    return 1
}

trap 'drop t1' EXIT

must "a labelled fork of ci runs true" boot incus exec ci -- /usr/local/bin/fork --name t1 -- true
name=$(labelled t1)
port=ws-f$(($(incus config get "$name" user.ws.uid) - 900000))
addr=$(incus config device get "$name" eth0 ipv4.address)
gateway=$(incus network get incusbr0 ipv4.address)
gateway=${gateway%/*}
second=${gateway%.*}.250
element="$addr . \"$port\""
acls=$(incus config device get ci eth0 security.acls)

must "the fork's port is $port" test "$(incus config device get "$name" eth0 host_name)" = "$port"
must "owned4 holds the fork's address and port" holds "$element" bridge ws_sources owned4
must "the service's file holds them, root's alone" bash -c "grep -qF '$element' /run/ws/forks/sets/forks.nft &&
    [ \"\$(stat -c '%a %u' /run/ws/forks/sets/forks.nft)\" = '600 0' ]"
must "vpn4 does not hold the fork, as ci takes no VPN" lacks "$addr" ip ws_guest_out vpn4
must "the fork reaches the bridge from its own address" incus exec "$name" -- ping -c 1 -W 5 "$gateway"
must "the fork takes a second address" incus exec "$name" -- ip address add "$second/24" dev eth0
must "a ping from the second address gets no answer" bash -c "! incus exec $name -- ping -c 1 -W 3 -I $second $gateway"
must "the fork drops the second address" incus exec "$name" -- ip address del "$second/24" dev eth0
must "the table reloads" systemctl reload incus-sources.service
must "owned4 keeps the fork after the reload" holds "$element" bridge ws_sources owned4
must "the fork reaches the bridge after the reload" incus exec "$name" -- ping -c 1 -W 5 "$gateway"
must "the running fork's NIC takes another ACL" incus config device set "$name" eth0 security.acls=ws-ingress
must "the service reloads" host_forks reload
must "the reload gives the fork ci's ACLs again" test "$(incus config device get "$name" eth0 security.acls)" = "$acls"
must "the plan is empty beside the running fork" bash -c "/usr/local/bin/ws ubuntu host setup --plan </dev/null"
must "Incus stops the fork alone" call incus stop --force "$name"
must "owned4 loses the fork at the stop that Incus made" waits lacks "$element" bridge ws_sources owned4
must "the service's file loses it too" bash -c "! grep -qF '$element' /run/ws/forks/sets/forks.nft"
# Only the Stopped hooks unset the address, which no reconcile does: so the event's line was read.
must "the event's hooks unset the fork's address" test -z "$(incus config device get "$name" eth0 ipv4.address)"
must "the plan is empty after the stop" bash -c "/usr/local/bin/ws ubuntu host setup --plan </dev/null"
drop t1
must "the plan is empty after the removal" bash -c "/usr/local/bin/ws ubuntu host setup --plan </dev/null"
