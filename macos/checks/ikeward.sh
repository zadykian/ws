#!/bin/bash
# The real Mac's checks of ikeward's switch beside the tunnel daemons: trials 11 to 16. Run as the
# Mac's user, as `ikeward.sh TRIAL [ARG...]`, where the page, macos/checks/README.md, says which
# step by hand comes before each call. It changes nothing: it reads the routes, the states and
# ws's status, and sudo reads ikeward's own.
set -uo pipefail

dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=macos/checks/lib.sh
. "$dir/lib.sh"

# run holds the daemons' states and the yield, and resolver the names' files. Tests move both.
run=${WS_RUN:-/var/run}
resolver=${WS_RESOLVER:-/etc/resolver}
yield_file=$run/ws-tunnel.yield

# daemon_ifaces prints the utun of each tunnel daemon whose state names one.
daemon_ifaces() {
    awk -F= '$1 == "interface" && $2 != "" { print $2 }' "$run"/ws-tunnel.*.state 2>/dev/null
}

# iface_of NETWORK prints the interface that carries the network's first host, the address after
# its own, whose odd last byte no class reads as a network. With no mask, route answers with the
# narrowest route that holds it: while on, ikeward's grant, or its halves over the floor.
iface_of() {
    local a=${1%/*}
    route -n get -inet "${a%.*}.$((${a##*.} + 1))" 2>&1 | awk '$1 == "interface:" { print $2 }'
}

# routed_by_daemon NETWORK succeeds where a tunnel daemon's utun carries the network.
routed_by_daemon() {
    local iface
    iface=$(iface_of "$1")
    if [ -n "$iface" ] && daemon_ifaces | grep -qxF "$iface"; then return 0; fi
    echo "$1's first host goes through '${iface:-no interface}', not a tunnel daemon's utun"
    return 1
}

# routed_by_ikeward NETWORK succeeds where a utun that no daemon owns carries the network.
routed_by_ikeward() {
    local iface
    iface=$(iface_of "$1")
    case $iface in
    utun*) ;;
    *)
        echo "$1's first host goes through '${iface:-no interface}', not a utun"
        return 1
        ;;
    esac
    if daemon_ifaces | grep -qxF "$iface"; then
        echo "$1's first host goes through a daemon's $iface, not ikeward's"
        return 1
    fi
}

# floor_stands NETWORK succeeds where the network's own route is a reject, its floor. With a mask,
# route answers with that prefix's own route, or with the default route where it has none.
floor_stands() {
    route -n get -inet "$1" 2>&1 | grep -Eq '^ *flags: <(.*,)?REJECT[,>]' && return 0
    echo "$1's own route is no reject: no floor stands there"
    return 1
}

# yield_holds NETWORK... succeeds where the yield file names each network.
yield_holds() {
    local net
    for net; do
        grep -qxF "$net" "$yield_file" 2>/dev/null || {
            echo "$yield_file does not name $net"
            return 1
        }
    done
}

# yield_gone succeeds where the yield file is missing or empty.
yield_gone() {
    [ ! -s "$yield_file" ] || {
        echo "$yield_file names $(tr '\n' ' ' <"$yield_file")"
        return 1
    }
}

# status_is CODE succeeds where ws macos ikeward status exits with CODE.
status_is() {
    local code=0
    "$ws" macos ikeward status >/dev/null 2>&1 || code=$?
    [ "$code" -eq "$1" ] || {
        echo "ws macos ikeward status exits $code, not $1"
        return 1
    }
}

# status_not CODE succeeds where ws macos ikeward status exits with any other code.
status_not() {
    local code=0
    "$ws" macos ikeward status >/dev/null 2>&1 || code=$?
    [ "$code" -ne "$1" ] || {
        echo "ws macos ikeward status exits $code"
        return 1
    }
}

# status_says PATTERN succeeds where a line of ws macos ikeward status matches the extended pattern.
status_says() {
    local out
    out=$("$ws" macos ikeward status 2>&1)
    grep -Eq "$1" <<<"$out"
}

# tiers prints each tunnel daemon's tier, as its state says.
tiers() { awk -F= '$1 == "tier" { print $2 }' "$run"/ws-tunnel.*.state 2>/dev/null; }

# clear_packets PCAP NETWORK... succeeds where the capture holds packets and none goes to a
# network. An encrypted packet goes to the server, so one to a network leaves in clear.
clear_packets() {
    local pcap=$1 net n
    shift
    [ "$(tcpdump -nr "$pcap" 2>/dev/null | grep -c .)" -gt 0 ] || {
        echo "$pcap holds no packet"
        return 1
    }
    for net; do
        n=$(tcpdump -nr "$pcap" "dst net $net" 2>/dev/null | grep -c .)
        [ "$n" -eq 0 ] || {
            echo "$n packets to $net went out in clear"
            return 1
        }
    done
}

# named_files prints each file of the names' directory whose first line names ikeward.
named_files() {
    local f
    for f in "$resolver"/*; do
        [ -f "$f" ] && head -n 1 "$f" | grep -qi ikeward && echo "$f"
    done
    return 0
}

# no_names succeeds where no names' file names ikeward.
no_names() {
    local left
    left=$(named_files)
    [ -z "$left" ] || {
        echo "ikeward's names' files stand: $(printf '%s' "$left" | tr '\n' ' ')"
        return 1
    }
}

# run_files prints what install may have left in /var/run: ikeward's directory and its keys.
run_files() {
    ls -d "$run"/ws-ikeward* 2>/dev/null
    find "$run" -maxdepth 2 \( -name '*.p12' -o -name '*.sswan' \) 2>/dev/null
}

# no_run_files succeeds where install left nothing in /var/run.
no_run_files() {
    local left
    left=$(run_files)
    [ -z "$left" ] || {
        echo "left in $run: $(printf '%s' "$left" | tr '\n' ' ')"
        return 1
    }
}

# no_sudo_ticket succeeds where sudo asks for a password: the last run left no ticket, so it
# called no sudo in this terminal.
no_sudo_ticket() {
    ! sudo -n true 2>/dev/null || {
        echo "sudo takes no password: a command ran it in this terminal"
        return 1
    }
}

# check11 daemon|on NETWORK... reads the routes before on and after off, and while on.
# check11 clear PCAP NETWORK... reads a capture of the uplink.
check11() {
    local when=${1:-} net
    [ $# -gt 0 ] && shift
    case $when in
    daemon)
        check "11 ikeward is off" status_is 5
        check "11 the yield is gone" yield_gone
        for net; do check "11 $net goes through a daemon's utun" routed_by_daemon "$net"; done
        ;;
    on)
        check "11 ikeward is on" status_is 0
        check "11 the yield names each network" yield_holds "$@"
        for net; do
            check "11 $net's own route is a reject, its floor" floor_stands "$net"
            check "11 $net goes through ikeward's utun, over its floor" routed_by_ikeward "$net"
        done
        ;;
    clear)
        local pcap=${1:-}
        [ $# -gt 0 ] && shift
        check "11 the capture holds no packet to a network, in clear" clear_packets "$pcap" "$@"
        ;;
    *)
        echo "usage: ikeward.sh 11 daemon NETWORK... | 11 on NETWORK... | 11 clear PCAP NETWORK..." >&2
        exit 2
        ;;
    esac
}

check12() {
    info "12 the daemons' tiers: $(tiers | tr '\n' ' ')"
    check "12 a tunnel daemon has a path to a server" test -n "$(tiers | grep -vx 'none')"
    check "12 the guard refuses" status_says '^guard: .* refuses'
    info "12 status: $("$ws" macos ikeward status 2>&1 | tr '\n' '|')"
}

# check13 reads status after the server came back, or with `down` after it went away again.
check13() {
    if [ "${1:-}" = down ]; then
        check "13 ikeward's status passes again" status_is 0
        check "13 status has no warning" test -z "$("$ws" macos ikeward status 2>&1 | grep '^warning:')"
        return
    fi
    check "13 status exits 1" status_is 1
    check "13 status warns of the server's path, and names off" status_says '^warning: .*ikeward off'
    info "13 status: $("$ws" macos ikeward status 2>&1 | tr '\n' '|')"
}

# check14 booted NETWORK... reads the Mac after the reboot, and `off` reads it after ws's off.
check14() {
    local when=${1:-} net
    [ $# -gt 0 ] && shift
    case $when in
    booted)
        check "14 ikeward is not on" status_not 0
        check "14 the yield is gone" yield_gone
        for net; do check "14 $net goes through a daemon's utun" routed_by_daemon "$net"; done
        info "14 names' files of ikeward that stand: $(named_files | tr '\n' ' ')"
        ;;
    off)
        check "14 ikeward is off" status_is 5
        check "14 no names' file names ikeward" no_names
        ;;
    *)
        echo "usage: ikeward.sh 14 booted NETWORK... | 14 off" >&2
        exit 2
        ;;
    esac
}

check15() {
    check "15 /var/run holds no file of the install" no_run_files
    check "15 ikeward's directory is root's" test "$(sudo stat -f %Su /etc/ikeward 2>&1)" = root
    check "15 ikeward is installed and off" status_is 5
    info "15 /etc/ikeward holds: $(sudo ls /etc/ikeward 2>&1 | tr '\n' ' ')"
}

# check16 reads the sudo ticket first: ws's status calls sudo, and would leave one.
check16() {
    check "16 setup's run called no sudo" no_sudo_ticket
    check "16 ikeward is still on" status_is 0
    check "16 the yield stands" test -s "$yield_file"
    check "16 setup's plan exits 0" plan_zero
    check "16 mise's status finds nothing missing" status_zero
}

main() {
    local arg=${1:-}
    [ $# -gt 0 ] && shift
    case $arg in
    11) check11 "$@" ;;
    12) check12 ;;
    13) check13 "$@" ;;
    14) check14 "$@" ;;
    15) check15 ;;
    16) check16 ;;
    *)
        echo "usage: ikeward.sh TRIAL [ARG...], TRIAL one of 11 to 16" >&2
        exit 2
        ;;
    esac
    finish
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
