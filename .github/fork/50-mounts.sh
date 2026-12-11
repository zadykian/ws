#!/bin/bash
# The fork cases of a fork's disk in its ancestors. ci runs a fork m1 that commits on a branch, and
# m1 a fork of its own. ci fetches the branch from /forks/NAME while m1 runs, once it stops and
# after a restart of the service. m1, started again, sees its fork's root again. A second fork of
# ci sees none of them. The host keeps no mount of a root. A trap removes the forks.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

# child prints the name of the fork made from $1.
child() { incus list "user.ws.parent=$1" --format csv --columns n; }
# none fails where the call after $1 fails, or prints a line of $1 whole. A negated grep of a pipe
# alone would pass where incus fails, as grep reads nothing.
none() {
    local out
    out=$(call "${@:2}") || return 1
    ! grep -qxF -- "$1" <<<"$out"
}
# fetched checks that ci fetches the branch m1 of the fork $1's repository, at its one commit.
fetched() {
    call incus exec ci -- bash -c "rm -rf /root/fetch-m1 && git init -q /root/fetch-m1 &&
        git -C /root/fetch-m1 fetch -q /forks/$1/root/m1 m1 && [ \"\$(git -C /root/fetch-m1 log -1 --format=%s FETCH_HEAD)\" = m1 ]"
}
# unmounted checks that the host keeps the fork $1's directory, and no mount there once a bind ends.
unmounted() {
    [ -d "/var/lib/ws/forks/$1/rootfs" ] &&
        waits 30 not_mounted "$1"
}
not_mounted() { ! findmnt "/var/lib/ws/forks/$1" >/dev/null; }
# cleared holds where the host keeps neither a mount nor a directory of each fork.
cleared() {
    local f
    for f; do
        not_mounted "$f" || return 1
        [ ! -e "/var/lib/ws/forks/$f" ] || return 1
    done
}
# sees waits in the fork $1 for the root of the fork $2. Its exec starts a stopped fork first.
sees() {
    boot incus exec ci -- /usr/local/bin/fork --label "$1" -- bash -c \
        "$(declare -f waits); waits 120 test -d /forks/$2/root"
}
trap 'drop m1 m2' EXIT

must "a fork m1 of ci commits on the branch m1" boot incus exec ci -- /usr/local/bin/fork --label m1 -- bash -c \
    'git init -q -b m1 /root/m1 && git -C /root/m1 -c user.name=m1 -c user.email=m1@ci commit -q --no-gpg-sign --allow-empty -m m1'
a=$(labelled m1)
must "the host keeps no mount of m1's root" unmounted "$a"
must "ci sees m1's root as its own root's" test "$(call incus exec ci -- stat -c %u "/forks/$a/root")" = 0
must "ci fetches m1's branch while m1 runs" fetched "$a"
# bash's test asks the kernel, which refuses a write to a read-only mount. Ubuntu 26.04's
# /usr/bin/test reads the mode bits alone, and so holds -w for root.
must "ci writes nothing in m1's root" call incus exec ci -- bash -c "test ! -w /forks/$a"
must "m1 makes a fork of its own" boot incus exec "$a" -- /usr/local/bin/fork --label m11 -- true
a1=$(child "$a")
ids=$(for f in "$a" "$a1"; do echo "fork-$(($(incus config get "$f" user.ws.uid) - 900000))"; done)
must "ci sees m1's fork" call incus exec ci -- test -d "/forks/$a1/root"
must "m1 sees its fork" call incus exec "$a" -- test -d "/forks/$a1/root"
# shellcheck disable=SC2016 # the fork's shell expands the glob
must "m1's fork sees no fork's root" call incus exec "$a1" -- bash -c 'for d in /forks/*/root; do [ ! -e "$d" ] || exit 1; done'
must "a second fork m2 of ci runs true" boot incus exec ci -- /usr/local/bin/fork --label m2 -- true
must "m2 sees nothing of its sibling m1" call incus exec "$(labelled m2)" -- test ! -e "/forks/$a/root"
# Its copy of ci took the devices of m1 and its fork, which bind an empty directory where kept.
must "m2 holds no device of m1 or its fork" none "$ids" incus config device list "$(labelled m2)"
must "m1 stops" guest_fork stop "$a"
must "ci fetches m1's branch while m1 is stopped" fetched "$a"
must "the service restarts" call systemctl restart ws-forks.service
must "ci fetches m1's branch after the restart" fetched "$a"
# Incus binds the host's empty directory as m1 starts. The service binds the root once it hears.
must "m1, started again, sees its fork's root" sees m1 "$a1"
must "the host keeps no mount of m1's fork's root" unmounted "$a1"
must "m1 and its fork go" guest_fork remove --tree --force "$a"
must "ci holds no device of either" none "$ids" incus config device list ci
must "the host holds neither mount nor directory" cleared "$a" "$a1"
must "Incus holds neither fork" none "$a"$'\n'"$a1" incus list --format csv --columns n
drop m2
must "the plan is empty after the removal" host_plan
