#!/bin/bash
# Check 34 of ubuntu/checks/README.md, as root on a host from the installer's LVM layout. It reads
# ZFS's ashift of the device under Incus's pool. It prints a line a check, ok or FAIL, and exits 1
# where any fails. It changes nothing.
set -uo pipefail

fails=0

pass() { printf 'ok   %s\n' "$1"; }
fail() {
    printf 'FAIL %s: %s\n' "$1" "$2"
    fails=$((fails + 1))
}

# check runs the command and prints ok where it succeeds, else FAIL with the last line it printed.
check() {
    local name=$1 out
    shift
    if out=$("$@" 2>&1); then pass "$name"; else fail "$name" "$(printf '%s' "$out" | tail -n 1)"; fi
}

# at_least succeeds where the number $2 is $3 or more, else names $1.
at_least() {
    [ "$2" -ge "$3" ] || {
        echo "$1 is $2, under $3"
        return 1
    }
}

main() {
    local device ashift
    device=$(incus storage get ws volatile.initial_source)
    ashift=$(zdb -l "$device" | awk '$1 == "ashift:" { print $2; exit }')
    check "34 the pool's vdev takes ashift 12 or more" at_least "the vdev's ashift" "${ashift:-0}" 12
    [ "$fails" -eq 0 ]
}

[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
