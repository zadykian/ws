#!/bin/bash
# The real machine's check of what a fork reaches through its host, as root on the host:
# ubuntu/checks/README.md. Run as
#
#   reach.sh 20 [guest=NAME...]
#
# Check 20 is a fork of each of two guests, whose NICs hold the egress ACL, and the stop of the
# first. It acts on the first two guests of the host's list, or of those that guest=NAME names. It
# prints a line a check, ok or FAIL, and exits 1 where any fails. It makes two forks and removes
# them.
set -uo pipefail

fails=0
ws=/usr/local/bin/ws
named=()

# shellcheck source=ubuntu/checks/forks-lib.sh
. "$(dirname "${BASH_SOURCE[0]}")/forks-lib.sh"

guests() {
    if [ ${#named[@]} -gt 0 ]; then printf '%s\n' "${named[@]}"; else list | cut -f1; fi
}

acls_are() {
    local got
    got=$(incus config device get "$1" eth0 security.acls)
    [ "$got" = "$2" ] || {
        echo "the NIC of $1 holds $got"
        return 1
    }
}

# fork_checks tries the forks PF and OF, each of its own guest: each NIC holds the egress ACL. Then
# the stop of PF.
fork_checks() {
    local pf=$1 of=$2
    check "20 the NIC of $pf holds ws-egress" acls_are "$pf" ws-egress,ws-ingress
    check "20 the NIC of $of holds ws-egress" acls_are "$of" ws-egress,ws-ingress
    check "20 a stop of $pf" "$ws" ubuntu host forks stop "$pf"
}

check20() {
    local p o pf of
    p=$(guests | head -n 1)
    o=$(guests | sed -n 2p)
    # shellcheck disable=SC2064 # expand the names before check20's locals go
    trap "sweep '$p' ws-check-20-; sweep '$o' ws-check-20-" EXIT
    forkrun 900 "$p" ws-check-20-first true >/dev/null 2>&1
    forkrun 900 "$o" ws-check-20-second true >/dev/null 2>&1 || {
        fail "20 a fork of $o is made" "the service refused it"
        return
    }
    pf=$(name_of "$p" ws-check-20-first)
    of=$(name_of "$o" ws-check-20-second)
    fork_checks "$pf" "$of"
}

main() {
    local arg
    [ $# -gt 0 ] || {
        echo "usage: reach.sh 20 [guest=NAME...]" >&2
        return 2
    }
    for arg in "$@"; do
        case $arg in
        guest=*) named+=("${arg#*=}") ;;
        esac
    done
    for arg in "$@"; do
        case $arg in
        20) check20 ;;
        guest=*) ;;
        *)
            echo "reach.sh: no check $arg here" >&2
            return 2
            ;;
        esac
    done
    [ "$fails" -eq 0 ]
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
