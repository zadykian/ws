#!/bin/bash
# The fork cases of the host's tables. ci runs a fork by fork run, and the host checks its port,
# ws-fN. owned4 and the service's file hold its address and port, and vpn4 does not, as ci takes no
# VPN. The fork reaches the bridge's resolver from its address alone: the ACL drops a ping of the
# host. A reload of the table keeps it. A reload of the service gives the fork ci's ACLs again. A
# stop that Incus makes takes it out. A trap removes it.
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
sets=/run/ws/forks/sets/forks.nft
# filed and unfiled ELEMENT: whether the service's file holds the element. The first checks that
# the file is root's alone too.
filed() { grep -qF -- "$1" "$sets" && [ "$(stat -c '%a %u' "$sets")" = '600 0' ]; }
unfiled() { ! grep -qF -- "$1" "$sets"; }
# unanswered FORK SOURCE RESOLVER holds where a connection from the address SOURCE gets no answer.
unanswered() { ! incus exec "$1" -- nc -z -w 3 -s "$2" "$3" 53; }

trap 'drop t1' EXIT

must "a labelled fork of ci runs true" boot incus exec ci -- /usr/local/bin/fork --label t1 -- true
name=$(labelled t1)
port=ws-f$(($(incus config get "$name" user.ws.uid) - 900000))
addr=$(incus config device get "$name" eth0 ipv4.address)
resolver=$(incus network get incusbr0 dns.nameservers)
resolver=${resolver%%,*}
second=${addr%.*}.250
element="$addr . \"$port\""
acls=$(incus config device get ci eth0 security.acls)

must "the fork's port is $port" test "$(incus config device get "$name" eth0 host_name)" = "$port"
must "owned4 holds the fork's address and port" holds "$element" bridge ws_sources owned4
must "the service's file holds them, root's alone" filed "$element"
must "vpn4 does not hold the fork, as ci takes no VPN" lacks "$addr" ip ws_guest_out vpn4
must "the fork reaches the bridge's resolver from its own address" incus exec "$name" -- nc -z -w 5 "$resolver" 53
must "the fork takes a second address" incus exec "$name" -- ip address add "$second/24" dev eth0
must "a connection from the second address gets no answer" unanswered "$name" "$second" "$resolver"
must "the fork drops the second address" incus exec "$name" -- ip address del "$second/24" dev eth0
must "the table reloads" systemctl reload incus-sources.service
must "owned4 keeps the fork after the reload" holds "$element" bridge ws_sources owned4
must "the fork reaches the resolver after the reload" incus exec "$name" -- nc -z -w 5 "$resolver" 53
must "the running fork's NIC takes another ACL" incus config device set "$name" eth0 security.acls=ws-ingress
must "the service reloads" host_forks reload
# The reload's reconcile outlives its reply, so the check waits, and reads the ACLs at each try. A
# probe takes the fork as its argument, as must's local name hides the case's.
ci_acls() { test "$(incus config device get "$1" eth0 security.acls)" = "$acls"; }
must "the reload gives the fork ci's ACLs again" waits 30 ci_acls "$name"
must "the plan is empty beside the running fork" host_plan
must "Incus stops the fork alone" call incus stop --force "$name"
must "owned4 loses the fork at the stop that Incus made" waits 30 lacks "$element" bridge ws_sources owned4
must "the service's file loses it too" unfiled "$element"
# Only the Stopped hooks unset the address, which no reconcile does: so the event's line was read.
# Their unset follows the tables' drop, so the check waits, and reads the address at each try.
addressless() { test -z "$(incus config device get "$1" eth0 ipv4.address)"; }
must "the event's hooks unset the fork's address" waits 30 addressless "$name"
must "the plan is empty after the stop" host_plan
drop t1
must "the plan is empty after the removal" host_plan
