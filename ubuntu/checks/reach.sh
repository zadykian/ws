#!/bin/bash
# The real machine's checks of what a guest reaches through its host, as root on the host:
# ubuntu/checks/README.md. Run as
#
#   reach.sh CHECK... [guest=NAME...] [VPN_TCP=ADDRESS:PORT] [VPN_NAME=NAME] [GIT_REPO=URL]
#
# CHECK is a check's number on the page. 16 is the VPN's guest, the one whose values hold
# WS_IKEWARD_VIA_HOST: its ACL and resolver, and a VPN's ADDRESS:PORT and NAME that it alone
# reaches. 18 is gh and git through the git proxy, with the owner's token, and its journal. 20 is a
# fork of the VPN's guest, which reaches the VPN, and a fork of another guest, which does not. It
# acts on each guest of the host's list, or on those that guest=NAME names. GIT_REPO is a repository
# on a server of git's that the VPN's guest lists. It prints a line a check, ok or FAIL, and exits 1
# where any fails. It reads GitHub and changes nothing but a temp dir in each guest, which it
# removes. Check 20 makes two forks and removes them.
set -uo pipefail

fails=0
ws=/usr/local/bin/ws
repo=zadykian/ws
named=()
vpn_tcp=
vpn_name=
git_repo=

# shellcheck source=ubuntu/checks/forks-lib.sh
. "$(dirname "${BASH_SOURCE[0]}")/forks-lib.sh"

guests() {
    if [ ${#named[@]} -gt 0 ]; then printf '%s\n' "${named[@]}"; else list | cut -f1; fi
}

address_of() { list | awk -F'\t' -v n="$1" '$1 == n { print $2 }'; }

# in_vpn4 succeeds where the host's set of the VPN's guests holds the address.
in_vpn4() {
    nft list set ip ws_guest_out vpn4 | grep -qE "(^|[[:space:],{])${1//./\\.}([[:space:],}]|\$)" || {
        echo "vpn4 holds no $1"
        return 1
    }
}

# private_guest prints the guest whose own values hold WS_IKEWARD_VIA_HOST: true, from DIR, as YAML
# reads a bool: True too, and a comment after it.
private_guest() {
    grep -liE '^WS_IKEWARD_VIA_HOST: *true *(#.*)?$' "${1:-/etc/ws/guests}"/*/values.yml 2>/dev/null |
        awk -F/ '{ print $(NF - 1) }'
}

# in_guest runs the command in the guest, as root with a cleared env, as a login would find it.
in_guest() {
    local g=$1
    shift
    incus exec "$g" -- env -i HOME=/root PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin "$@"
}

acls_are() {
    local got
    got=$(incus config device get "$1" eth0 security.acls)
    [ "$got" = "$2" ] || {
        echo "the NIC of $1 holds $got"
        return 1
    }
}

# connects succeeds where the guest opens ADDRESS:PORT within five seconds.
connects() { in_guest "$1" timeout 5 bash -c ": >/dev/tcp/${2%:*}/${2##*:}"; }

# routed_from succeeds where the host routes a packet from the address out ikeward0, to the address of
# ADDRESS:PORT.
routed_from() {
    ip -4 route get "${2%:*}" from "$1" iif incusbr0 | grep -q ' dev ikeward0 ' || {
        echo "the host routes ${2%:*} from $1 by: $(ip -4 route get "${2%:*}" from "$1" iif incusbr0 2>&1 | head -n 1)"
        return 1
    }
}

# routed_out succeeds where the host routes a packet of the guest's to ADDRESS out ikeward0.
routed_out() { routed_from "$(address_of "$1")" "$2"; }

check16() {
    local g p o
    p=$(private_guest)
    [ "$(printf '%s' "$p" | grep -c .)" = 1 ] || {
        fail "16 one guest holds WS_IKEWARD_VIA_HOST" "found: $(printf '%s' "$p" | tr '\n' ' ')"
        return
    }
    check "16 the host's VPN is up" /usr/local/sbin/ikeward status
    check "16 the NIC of $p holds ws-egress-vpn" acls_are "$p" ws-egress-vpn,ws-ingress
    for g in $(guests); do
        [ "$g" = "$p" ] || check "16 the NIC of $g holds ws-egress" acls_are "$g" ws-egress,ws-ingress
    done
    check "16 $p routes the VPN's domains to its resolver" incus exec "$p" -- test -f /etc/systemd/resolved.conf.d/ws-vpn.conf
    check "16 $p's eth0 takes every other name" incus exec "$p" -- test -f /etc/systemd/network/10-netplan-eth0.network.d/ws-vpn.conf
    check "16 $p resolves a name outside the VPN" in_guest "$p" getent hosts github.com
    if [ -n "$vpn_name" ]; then
        check "16 $p resolves $vpn_name by the VPN's resolver" in_guest "$p" resolvectl query "$vpn_name"
    fi
    if [ -n "$vpn_tcp" ]; then
        check "16 the host routes $p to ${vpn_tcp%:*} out ikeward0" routed_out "$p" "$vpn_tcp"
        check "16 $p reaches $vpn_tcp" connects "$p" "$vpn_tcp"
    fi
    for o in $(guests); do
        [ "$o" != "$p" ] || continue
        [ -z "$vpn_name" ] || check "16 $o resolves no $vpn_name" bash -c "! incus exec $o -- getent hosts $vpn_name"
        [ -z "$vpn_tcp" ] || check "16 $o reaches no $vpn_tcp" bash -c "$(declare -f in_guest connects); ! connects $o $vpn_tcp"
    done
}

# fork_address prints the address of the fork's NIC. A fork runs Docker, so its list shows
# docker0's address too.
fork_address() { incus config device get "$1" eth0 ipv4.address; }

# reaches_none succeeds where the instance opens no ADDRESS:PORT but its own sshd, so that an exec
# that fails reports no false ok.
reaches_none() {
    connects "$1" 127.0.0.1:22 || {
        echo "$1 opens not even its own sshd"
        return 1
    }
    ! connects "$1" "$2"
}

# took_over succeeds where an address that a stopped fork held, put on the instance's eth0, reaches
# no ADDRESS:PORT: the host's tables name no such source. The address goes off again. Its nc must
# reach the instance's own sshd first, and 97 marks nc's failure, as a failed exec exits 1 too.
took_over() {
    local rc=0
    # shellcheck disable=SC2016 # the instance's shell expands them
    incus exec "$1" -- sh -c 'ip addr add "$1/32" dev eth0 || exit 99; s=98; nc -s "$1" -z -w 5 127.0.0.1 22 &&
        { nc -s "$1" -z -w 5 "${2%:*}" "${2##*:}"; s=$?; [ $s != 1 ] || s=97; }; ip addr del "$1/32" dev eth0; exit $s' sh "$2" "$3" || rc=$?
    case $rc in
    97) return 0 ;;
    0) echo "$1 reached $3 under the address of a stopped fork" ;;
    98) echo "$1 reached not even its own sshd under the address $2" ;;
    99) echo "$1 could not take the address $2" ;;
    *) echo "$1 ran no probe: its exec exited $rc" ;;
    esac
    return 1
}

# absent_from_vpn4 succeeds where the host's set of the VPN's guests holds no such address.
absent_from_vpn4() {
    ! in_vpn4 "$1" >/dev/null 2>&1 || {
        echo "vpn4 holds $1 still"
        return 1
    }
}

# vpn_fork_checks tries the fork PF of the VPN's guest: its ACLs, its place in vpn4, its route and its
# reach. Then its stop: vpn4 loses the address, and the other guest's fork OF takes it and reaches nothing.
vpn_fork_checks() {
    local pf=$1 of=$2 addr
    addr=$(fork_address "$pf")
    [ -n "$addr" ] || {
        fail "20 the NIC of $pf holds an address" "incus names none"
        return
    }
    check "20 the NIC of $pf holds ws-egress-vpn" acls_are "$pf" ws-egress-vpn,ws-ingress
    check "20 vpn4 holds the address $addr of $pf" in_vpn4 "$addr"
    check "20 the host routes $pf to ${vpn_tcp%:*} out ikeward0" routed_from "$addr" "$vpn_tcp"
    check "20 $pf reaches $vpn_tcp" connects "$pf" "$vpn_tcp"
    check "20 the NIC of $of holds ws-egress" acls_are "$of" ws-egress,ws-ingress
    check "20 $of reaches no $vpn_tcp" reaches_none "$of" "$vpn_tcp"
    check "20 a stop of $pf" "$ws" ubuntu host forks stop "$pf"
    check "20 vpn4 holds no address of $pf after its stop" absent_from_vpn4 "$addr"
    check "20 $of reaches no $vpn_tcp under the address of $pf" took_over "$of" "$addr" "$vpn_tcp"
}

check20() {
    local p o pf of
    [ -n "$vpn_tcp" ] || {
        fail "20 VPN_TCP is given" "pass VPN_TCP=ADDRESS:PORT"
        return
    }
    p=$(private_guest)
    [ "$(printf '%s' "$p" | grep -c .)" = 1 ] || {
        fail "20 one guest holds WS_IKEWARD_VIA_HOST" "found: $(printf '%s' "$p" | tr '\n' ' ')"
        return
    }
    o=$(guests | grep -vx "$p" | head -n 1)
    [ -n "$o" ] || {
        fail "20 a second guest is listed" "the host lists the VPN's guest alone"
        return
    }
    # shellcheck disable=SC2064 # the names expand now, as the trap runs after check20's locals are gone
    trap "sweep '$p' ws-check-20-; sweep '$o' ws-check-20-" EXIT
    forkrun 900 "$p" ws-check-20-vpn true >/dev/null 2>&1 || {
        fail "20 a fork of $p is made" "the service refused it"
        return
    }
    forkrun 900 "$o" ws-check-20-other true >/dev/null 2>&1 || {
        fail "20 a fork of $o is made" "the service refused it"
        return
    }
    pf=$(name_of "$p" ws-check-20-vpn)
    of=$(name_of "$o" ws-check-20-other)
    vpn_fork_checks "$pf" "$of"
}

# has_call succeeds where the journal's file holds a line of the guest's call to a host that the
# pattern matches, with a status below 400.
has_call() {
    grep -qE "^guest=$2 method=\"[A-Z]+\" host=\"$3\" path=\"[^\"]*\" status=[23][0-9][0-9]\$" "$1" || {
        echo "the journal holds no call of $2 to $3"
        return 1
    }
}

# tokenless succeeds where the file holds no shape of a GitHub token. grep prints no line of it.
tokenless() {
    ! grep -qE 'gh[opsu]_[A-Za-z0-9]{36}|github_pat_' "$1" || {
        echo "$1 holds a token's shape"
        return 1
    }
}

owner() { [ -n "$(in_guest "$1" gh api user --jq .login)" ]; }

# release_download takes the latest release's ws.sha256 into a temp dir of the guest's, which goes.
release_download() {
    # shellcheck disable=SC2016 # the guest's shell expands them
    in_guest "$1" sh -ec 'd=$(mktemp -d); trap "rm -rf \"$d\"" EXIT
        gh release download -R "$1" --pattern ws.sha256 -D "$d"; test -s "$d/ws.sha256"' sh "$repo"
}

# run_log reads the log of the latest run that ended, which Actions keeps on its blob hosts.
run_log() {
    local id
    id=$(in_guest "$1" gh run list -R "$repo" -L 1 -s completed --json databaseId --jq '.[0].databaseId') || return 1
    [ -n "$(in_guest "$1" gh run view "$id" -R "$repo" --log | head -c 64)" ]
}

check18() {
    local g since log p
    log=$(mktemp)
    p=$(private_guest)
    [ -z "$git_repo" ] || [ -n "$p" ] || fail "18 a guest holds WS_IKEWARD_VIA_HOST, for GIT_REPO" "none does"
    for g in $(guests); do
        since=$(date +%s)
        printf 'info %s runs %s\n' "$g" "$(in_guest "$g" gh --version | head -n 1)"
        check "18 $g: gh auth status passes" in_guest "$g" gh auth status
        check "18 $g: gh api user names the owner" owner "$g"
        check "18 $g: gh release download follows its redirect" release_download "$g"
        check "18 $g: gh run view --log reads Actions' blob hosts" run_log "$g"
        check "18 $g: git lists ws's main" in_guest "$g" git ls-remote https://github.com/$repo refs/heads/main
        if [ -n "$git_repo" ] && [ "$g" = "$p" ]; then
            check "18 $g: git lists $git_repo by its server's route" in_guest "$g" git ls-remote "$git_repo" HEAD
        fi
        sleep 2
        journalctl -u "ws-git-proxy@$g.service" --since "@$since" -o cat --no-pager >"$log"
        check "18 the journal holds $g's call to the API" has_call "$log" "$g" 'api\.github\.com'
        check "18 the journal holds $g's call to a release's asset" has_call "$log" "$g" '[a-z.-]*githubusercontent\.com'
        check "18 the journal holds $g's call to a blob host" has_call "$log" "$g" 'productionresultssa[0-9]+\.blob\.core\.windows\.net'
        check "18 the journal holds $g's call of git" has_call "$log" "$g" 'github\.com'
        journalctl -u "ws-git-proxy@$g.service" -o cat --no-pager >"$log"
        check "18 the journal of $g's git proxy holds no token" tokenless "$log"
    done
    rm -f -- "$log"
}

main() {
    local arg
    [ $# -gt 0 ] || {
        echo "usage: reach.sh CHECK... [guest=NAME...] [VPN_TCP=ADDRESS:PORT] [VPN_NAME=NAME] [GIT_REPO=URL]" >&2
        return 2
    }
    for arg in "$@"; do
        case $arg in
        guest=*) named+=("${arg#*=}") ;;
        VPN_TCP=*) vpn_tcp=${arg#*=} ;;
        VPN_NAME=*) vpn_name=${arg#*=} ;;
        GIT_REPO=*) git_repo=${arg#*=} ;;
        esac
    done
    [ -n "$(guests)" ] || {
        fail "a guest is listed" "the host lists none, or its list failed"
        return 1
    }
    for arg in "$@"; do
        case $arg in
        16) check16 ;;
        18) check18 ;;
        20) check20 ;;
        *=*) ;;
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
