#!/bin/bash
# The fork cases of Incus's filter of a fork's addresses, on a fork that main runs. The ACL drops a
# ping of the host, so the fork reaches the bridge's resolver alone.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

# filtered FORK holds where Incus's chain of the fork's frames drops one from another address, in ARP
# too. gone FORK holds where Incus's table lists, and holds no chain of the fork's.
filtered() {
    local chain
    chain=$(nft list chain bridge incus "in.$1.eth0") &&
        grep -qF "iifname \"$port\" ip saddr != $addr drop" <<<"$chain" &&
        grep -qF "iifname \"$port\" arp saddr ip != $addr drop" <<<"$chain"
}
gone() {
    local table
    table=$(nft list table bridge incus) && ! grep -qF "chain in.$1.eth0 {" <<<"$table"
}
# unanswered FORK SOURCE RESOLVER holds where a connection from the address SOURCE gets no answer.
unanswered() { ! incus exec "$1" -- nc -z -w 3 -s "$2" "$3" 53; }

trap 'drop t1' EXIT

must "a labelled fork of main runs true" boot incus exec main -- /usr/local/bin/fork --label t1 -- true
name=$(labelled t1)
port=ws-f$(($(incus config get "$name" user.ws.uid) - 900000))
addr=$(incus config device get "$name" eth0 ipv4.address)
resolver=$(incus network get incusbr0 dns.nameservers)
resolver=${resolver%%,*}
second=${addr%.*}.5

must "the fork's port is $port" test "$(incus config device get "$name" eth0 host_name)" = "$port"
must "Incus lets the fork send from its address alone" filtered "$name"
must "the fork reaches the bridge's resolver from its own address" incus exec "$name" -- nc -z -w 5 "$resolver" 53
must "the fork takes a second address" incus exec "$name" -- ip address add "$second/24" dev eth0
must "a connection from the second address gets no answer" unanswered "$name" "$second" "$resolver"
must "the fork drops the second address" incus exec "$name" -- ip address del "$second/24" dev eth0
must "the guests' way out reloads" systemctl reload incus-guest-out.service
must "Incus's rules outlive the reload" filtered "$name"
must "the fork reaches the resolver after the reload" incus exec "$name" -- nc -z -w 5 "$resolver" 53
must "the plan is empty beside the running fork" host_plan
must "Incus stops the fork alone" call incus stop --force "$name"
must "Incus takes the stopped fork's rules away" waits 30 gone "$name"
must "the plan is empty after the stop" host_plan
kept() { test "$(incus config device get "$1" eth0 ipv4.address)" = "$addr"; }
must "the stopped fork keeps its address" kept "$name"
must "the fork starts again" boot incus exec main -- /usr/local/bin/ws ubuntu guest fork start "$name"
must "the started fork keeps its address" kept "$name"
must "Incus holds the started fork to it" filtered "$name"
must "the fork reaches the resolver from it again" incus exec "$name" -- nc -z -w 5 -s "$addr" "$resolver" 53
drop t1
must "the plan is empty after the removal" host_plan
