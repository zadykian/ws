#!/bin/bash
# The real machine's check of the registry mirrors after a day of use, as root on the host:
# ubuntu/checks/forks.md. Run as
#
#   mirrors.sh 25 guest=NAME
#
# Check 25 prints each mirror's hits, which fail where no mirror counts one. Then it stops the
# docker.io mirror, has the guest pull an image that it lacks and remove it, and starts the mirror
# again. It prints a line a check, ok, FAIL or info, and exits 1 where any fails. A trap starts
# the mirror again where the script ends with it stopped.
set -uo pipefail

fails=0
ws=/usr/local/bin/ws
confs=/etc/ws/registry
unit='ws-registry@docker.io.service'
# A small image, which a guest that runs this check should lack.
image=docker.io/library/alpine:3.20.3
total_hits=0

# shellcheck source=ubuntu/checks/forks-lib.sh
. "$(dirname "${BASH_SOURCE[0]}")/forks-lib.sh"

# debug_addr prints the address of the debug server that the mirror's config names.
debug_addr() { awk '/^  debug:/ { d = 1; next } d && $1 == "addr:" { print $2; exit }' "$1"; }

# hits_in prints the sum of the hits that the counters of /debug/vars hold.
hits_in() { printf '%s\n' "$1" | grep -oiE '"hits": *[0-9]+' | grep -oE '[0-9]+' | awk '{ s += $1 } END { print s + 0 }'; }

# some_hit succeeds where the total is above 0.
some_hit() {
    [ "$1" -gt 0 ] || {
        echo "no mirror counts a hit: a guest's pull never reached one"
        return 1
    }
}

# counted prints the hits of each mirror of the host, and keeps their sum in total_hits. A mirror
# whose debug server does not answer fails, as its hits are unknown, not 0.
counted() {
    local conf up addr vars hits total=0
    for conf in "$confs"/*.yml; do
        up=$(basename "$conf" .yml)
        [ "$up" != cache ] || continue
        addr=$(debug_addr "$conf")
        vars=$(curl -sf --max-time 10 "http://$addr/debug/vars") || {
            fail "25 $up's debug server answers" "${addr:-its config names none}"
            continue
        }
        hits=$(hits_in "$vars")
        info "$up: $hits hits at $addr"
        total=$((total + hits))
    done
    total_hits=$total
}

# lacks succeeds where the guest holds no such image, which this check would remove.
lacks() {
    ! incus exec "$1" -- docker image inspect "$2" >/dev/null 2>&1 || {
        echo "$1 holds $2: remove it first"
        return 1
    }
}

# pulled succeeds where the guest pulls the image and removes it again.
pulled() {
    timeout 300 incus exec "$1" -- docker pull --quiet "$2" >/dev/null &&
        incus exec "$1" -- docker rmi "$2" >/dev/null
}

check25() {
    local g=$1 before
    counted
    check "25 a mirror counts a hit" some_hit "$total_hits"
    before=$fails
    check "25 the guest lacks $image" lacks "$g" "$image"
    [ "$fails" -eq "$before" ] || return
    trap 'systemctl start "$unit"' EXIT
    check "25 the docker.io mirror stops" systemctl stop "$unit"
    check "25 $g pulls $image with the mirror stopped" pulled "$g" "$image"
    check "25 the docker.io mirror starts again" systemctl start "$unit"
    check "25 the mirror runs" systemctl is-active --quiet "$unit"
}

main() {
    local arg guest='' status=0
    [ $# -gt 0 ] || {
        echo "usage: mirrors.sh 25 guest=NAME" >&2
        return 2
    }
    for arg in "$@"; do
        case $arg in
        guest=*) guest=${arg#*=} ;;
        esac
    done
    begin "$guest" || return
    for arg in "$@"; do
        case $arg in
        25) check25 "$guest" ;;
        guest=*) ;;
        *)
            echo "mirrors.sh: no check $arg here" >&2
            status=2
            break
            ;;
        esac
    done
    [ "$status" -eq 0 ] || return "$status"
    [ "$fails" -eq 0 ]
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
