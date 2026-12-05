#!/bin/bash
# The fork cases of a fork's disk in its ancestors. ci runs a fork m1 that commits on a branch, and
# m1 a fork of its own. ci fetches the branch from /forks/NAME while m1 runs, once it stops and
# after a restart of the service. A second fork of ci sees none of them. A trap removes the forks.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

# child prints the name of the fork made from $1.
child() { incus list "user.ws.parent=$1" --format csv --columns n; }
# fetched checks that ci fetches the branch m1 of the fork $1's repository, at its one commit.
fetched() {
    call incus exec ci -- bash -c "rm -rf /root/fetch-m1 && git init -q /root/fetch-m1 &&
        git -C /root/fetch-m1 fetch -q /forks/$1/root/m1 m1 && [ \"\$(git -C /root/fetch-m1 log -1 --format=%s FETCH_HEAD)\" = m1 ]"
}
# mounted checks that the host holds the fork $1's root at its directory, read-only.
mounted() { findmnt -n -o OPTIONS "/var/lib/ws/forks/$1" | tr , '\n' | grep -qx ro; }
cleanup() {
    local a
    a=$(labelled m1) || true
    [ -z "$a" ] || guest_fork remove --tree --force "$a" >/dev/null 2>&1 || true
    drop m1
    drop m2
}
trap cleanup EXIT

must "a fork m1 of ci commits on the branch m1" boot incus exec ci -- /usr/local/bin/fork --name m1 -- bash -c \
    'git init -q -b m1 /root/m1 && git -C /root/m1 -c user.name=m1 -c user.email=m1@ci commit -q --no-gpg-sign --allow-empty -m m1'
a=$(labelled m1)
must "the host holds m1's root read-only" mounted "$a"
must "ci sees m1's root as its own root's" test "$(call incus exec ci -- stat -c %u "/forks/$a/root")" = 0
must "ci fetches m1's branch while m1 runs" fetched "$a"
must "ci writes nothing in m1's root" bash -c "! timeout 60 incus exec ci -- touch /forks/$a/x"
must "m1 makes a fork of its own" boot incus exec "$a" -- /usr/local/bin/fork --name m11 -- true
a1=$(child "$a")
must "ci and m1 both see m1's fork" bash -c "timeout 60 incus exec ci -- test -d /forks/$a1/root &&
    timeout 60 incus exec $a -- test -d /forks/$a1/root"
# shellcheck disable=SC2016 # the fork's shell expands the glob
must "m1's fork sees no fork's root" call incus exec "$a1" -- bash -c 'for d in /forks/*/root; do [ ! -e "$d" ] || exit 1; done'
must "a second fork m2 of ci runs true" boot incus exec ci -- /usr/local/bin/fork --name m2 -- true
must "m2 sees nothing of its sibling m1" call incus exec "$(labelled m2)" -- test ! -e "/forks/$a/root"
must "m1 stops" guest_fork stop "$a"
must "the host holds the stopped m1's root" mounted "$a"
must "ci fetches m1's branch while m1 is stopped" fetched "$a"
must "the service restarts" call systemctl restart ws-forks.service
must "the restart keeps the mount" mounted "$a"
must "ci fetches m1's branch after the restart" fetched "$a"
ids=$(for f in "$a" "$a1"; do echo "fork-$(($(incus config get "$f" user.ws.uid) - 900000))"; done)
must "m1 and its fork go" guest_fork remove --tree --force "$a"
must "ci holds no device of either" bash -c "! incus config device list ci | grep -qxF '$ids'"
must "the host holds neither mount nor directory" bash -c "! findmnt /var/lib/ws/forks/$a >/dev/null &&
    ! findmnt /var/lib/ws/forks/$a1 >/dev/null && [ ! -e /var/lib/ws/forks/$a ] && [ ! -e /var/lib/ws/forks/$a1 ]"
must "Incus holds neither fork" bash -c "! incus info $a >/dev/null 2>&1 && ! incus info $a1 >/dev/null 2>&1"
drop m2
must "the plan is empty after the removal" bash -c "/usr/local/bin/ws ubuntu host setup --plan </dev/null"
