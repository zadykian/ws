#!/bin/bash
# The real machine's checks of forks over a host's reboot and a host's ws update, run as root on
# the host (ubuntu/checks/forks.md) as
#
#   forks-life.sh CHECK STEP [guest=NAME]
#
# Checks 23 and 24 take two runs, with a step by hand between them. STEP prepare makes a running
# fork and a stopped one of the guest, and keeps their names in /var/tmp/ws-forks-check. Then the
# host reboots (23), or runs ws update and ws ubuntu host setup (24). STEP verify reads the names
# and checks. STEP clean removes the forks that the checks made, and the state. The script prints
# a line a check, ok, FAIL or info, and exits 1 where any fails. No trap removes the forks, which
# the step by hand needs.
set -uo pipefail

fails=0
ws=/usr/local/bin/ws
state=/var/tmp/ws-forks-check
guest=''
check_no=''
step=''
marker=/root/ws-check-marker

# shellcheck source=ubuntu/checks/forks-lib.sh
. "$(dirname "${BASH_SOURCE[0]}")/forks-lib.sh"

# waits runs the command every 3 seconds until it passes, for at most SECONDS.
waits() {
    local seconds=$1 _
    shift
    for _ in $(seq $((seconds / 3 + 1))); do
        "$@" && return 0
        sleep 3
    done
    "$@"
}

# marker_is succeeds where the fork's file of the checks holds the label.
marker_is() { [ "$(incus exec "$1" -- cat "$marker" 2>/dev/null)" = "$2" ]; }

# shown_in succeeds where the guest shows the fork's /root at /forks/NAME with the label's file.
shown_in() { [ "$(incus exec "$1" -- cat "/forks/$2$marker" 2>/dev/null)" = "$3" ]; }

# unmounted succeeds where the host shows no mount at the fork's directory in its ancestors' view.
unmounted() { ! findmnt -n "/var/lib/ws/forks/$1" >/dev/null 2>&1; }

# in_sets succeeds where owned4, the host's set of the guests' sources, holds the fork's address.
# Where the fork's NIC holds the VPN's ACL, vpn4 holds it too.
in_sets() {
    local addr
    addr=$(incus config device get "$1" eth0 ipv4.address)
    if [ -z "$addr" ] || ! nft list set bridge ws_sources owned4 | grep -qwF "$addr"; then
        echo "owned4 holds no address of $1"
        return 1
    fi
    case $(incus config device get "$1" eth0 security.acls) in
    *ws-egress-vpn*)
        nft list set ip ws_guest_out vpn4 | grep -qwF "$addr" || {
            echo "vpn4 holds no $addr of $1"
            return 1
        }
        ;;
    esac
}

# host_sha and fork_sha print the SHA-256 of ws on the host and in the fork.
host_sha() { sha256sum /usr/local/bin/ws | cut -d' ' -f1; }
fork_sha() { incus exec "$1" -- sha256sum /usr/local/bin/ws | cut -d' ' -f1; }

# same_ws succeeds where the fork holds the host's ws.
same_ws() { [ "$(fork_sha "$1")" = "$(host_sha)" ]; }

# differs succeeds where the file holds a value and VALUE is another. An empty one, as a failed
# read leaves, shows no change.
differs() {
    local was
    was=$(cat "$1" 2>/dev/null)
    [ -n "$was" ] && [ -n "$2" ] && [ "$was" != "$2" ] || {
        echo "saved '$was', now '$2'"
        return 1
    }
}

# ws_changed succeeds where the host's ws is no longer the one that the prepare saw.
ws_changed() { differs "$state/24-sha" "$(host_sha)"; }

# forks_run prints the invocation of ws-forks.service, which a start of the service changes.
forks_run() { systemctl show -p InvocationID --value ws-forks.service; }

# service_restarted succeeds where the service started since the prepare.
service_restarted() { differs "$state/24-run" "$(forks_run)"; }

# make_pair makes the guest's running fork of the label RUN and its stopped fork of the label
# STOP, each with the marker file. It keeps the guest and the labels in the state file first, so
# that clean removes what a prepare that failed partway made.
make_pair() {
    local g=$1 run=$2 stop=$3
    # shellcheck disable=SC2016 # the fork's shell expands them
    mkdir -p "$state" && printf '%s\n' "$g" "$run" "$stop" >"$state/$check_no" &&
        forkrun 900 "$g" "$run" sh -c 'echo "$1" >"$2"' sh "$run" "$marker" &&
        forkrun 900 "$g" "$stop" sh -c 'echo "$1" >"$2"' sh "$stop" "$marker" &&
        "$ws" ubuntu host forks stop "$(name_of "$g" "$stop")"
}

# prepared reads the state file into g, run and stop, or fails where the check ran no prepare.
prepared() {
    [ -s "$state/$check_no" ] || {
        fail "$check_no a prepare ran" "no $state/$check_no: run STEP prepare first"
        return 1
    }
    {
        read -r g
        read -r run
        read -r stop
    } <"$state/$check_no"
}

prepare() {
    local run=ws-check-$check_no-run stop=ws-check-$check_no-stop
    [ -n "$guest" ] || {
        echo "STEP prepare needs guest=NAME" >&2
        return 2
    }
    begin "$guest" || return
    make_pair "$guest" "$run" "$stop" || {
        fail "$check_no the pair is made" "a fork was refused or its stop failed"
        return
    }
    check "$check_no the host lists $run running" listed_as "$guest" "$run" running
    check "$check_no the host lists $stop stopped" listed_as "$guest" "$stop" stopped
    check "$check_no the running fork holds the marker" marker_is "$(name_of "$guest" "$run")" "$run"
    [ "$check_no" = 24 ] || return 0
    host_sha >"$state/24-sha"
    forks_run >"$state/24-run"
    check "24 the running fork holds the host's ws before the update" same_ws "$(name_of "$guest" "$run")"
}

check23() {
    local g run stop r s
    prepared || return
    info "the host is up: $(uptime -s)"
    check "23 ws-forks.service is active" systemctl is-active --quiet ws-forks.service
    check "23 the running fork returns" waits 180 listed_as "$g" "$run" running
    check "23 the stopped fork stays stopped" listed_as "$g" "$stop" stopped
    r=$(name_of "$g" "$run")
    s=$(name_of "$g" "$stop")
    [ -n "$r" ] && [ -n "$s" ] || {
        fail "23 the host lists both forks" "run '$r', stop '$s'"
        return
    }
    check "23 $r holds its own name as its mark" marked "$r"
    check "23 $r holds its marker file" waits 60 marker_is "$r" "$run"
    check "23 $r's Rex socket is inactive" rex_idle "$r"
    check "23 the sets hold the address of $r" in_sets "$r"
    check "23 $g shows the root of $r at /forks/$r" shown_in "$g" "$r" "$run"
    check "23 the host shows no mount at the directory of $r" unmounted "$r"
    check "23 the host starts $s" "$ws" ubuntu host forks start "$s"
    check "23 $s holds its marker file" marker_is "$s" "$stop"
    check "23 the sets hold the address of $s" in_sets "$s"
    check "23 $g shows the root of $s at /forks/$s" shown_in "$g" "$s" "$stop"
}

check24() {
    local g run stop r s
    prepared || return
    r=$(name_of "$g" "$run")
    s=$(name_of "$g" "$stop")
    [ -n "$r" ] && [ -n "$s" ] || {
        fail "24 the host lists both forks" "run '$r', stop '$s'"
        return
    }
    check "24 the host's ws changed since the prepare" ws_changed
    check "24 ws-forks.service started since the prepare" service_restarted
    check "24 the running fork $r takes the host's ws" waits 180 same_ws "$r"
    check "24 the stopped fork $s stays stopped" listed_as "$g" "$stop" stopped
    check "24 the host starts $s" "$ws" ubuntu host forks start "$s"
    check "24 $s holds the host's ws" waits 60 same_ws "$s"
}

main() {
    local arg
    for arg in "$@"; do
        case $arg in
        23 | 24) check_no=$arg ;;
        prepare | verify | clean) step=$arg ;;
        guest=*) guest=${arg#*=} ;;
        *)
            echo "usage: forks-life.sh 23|24 prepare|verify|clean [guest=NAME]" >&2
            return 2
            ;;
        esac
    done
    [ -n "$check_no" ] && [ -n "$step" ] || {
        echo "usage: forks-life.sh 23|24 prepare|verify|clean [guest=NAME]" >&2
        return 2
    }
    case $step in
    prepare) prepare || return ;;
    verify) check"$check_no" ;;
    clean)
        prepared || return
        sweep "$g" "ws-check-$check_no-"
        rm -f "$state/$check_no" "$state/$check_no-sha" "$state/$check_no-run"
        ;;
    esac
    [ "$fails" -eq 0 ]
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
