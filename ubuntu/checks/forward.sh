#!/bin/bash
# The real machine's checks of what a guest reaches through its host, as root on the host:
# ubuntu/checks/README.md. Run as
#
#   forward.sh CHECK... [guest=NAME...] [VPN_TCP=ADDRESS:PORT] [VPN_NAME=NAME] [GIT_REPO=URL]
#
# CHECK is a check's number on the page. 16 is the VPN's guest, the one whose values hold
# WS_PRIVATE_NETWORK: its ACL and resolver, and a VPN's ADDRESS:PORT and NAME that it alone reaches.
# 18 is gh and git through the forwarder, with the owner's token, and its journal. It acts on each
# guest of the host's list, or on those that guest=NAME names. GIT_REPO is a repository on a server
# of git's that the VPN's guest lists. It prints a line a check, ok or FAIL, and exits 1 where any
# fails. It reads GitHub and changes nothing but a temp dir in each guest, which it removes.
set -uo pipefail

fails=0
ws=/usr/local/bin/ws
repo=zadykian/ws
named=()
vpn_tcp=
vpn_name=
git_repo=

pass() { printf 'ok   %s\n' "$1"; }
fail() {
    printf 'FAIL %s: %s\n' "$1" "$2"
    fails=$((fails + 1))
}

check() {
    local name=$1 out
    shift
    if out=$("$@" 2>&1); then pass "$name"; else fail "$name" "$(printf '%s' "$out" | tail -n 1)"; fi
}

list() { "$ws" ubuntu host guests list | awk -F'\t' 'NF == 3'; }

guests() {
    if [ ${#named[@]} -gt 0 ]; then printf '%s\n' "${named[@]}"; else list | cut -f1; fi
}

address_of() { list | awk -F'\t' -v n="$1" '$1 == n { print $2 }'; }

# private_guest prints the guest whose own values hold WS_PRIVATE_NETWORK: true, from DIR, as YAML
# reads a bool: True too, and a comment after it.
private_guest() {
    grep -liE '^WS_PRIVATE_NETWORK: *true *(#.*)?$' "${1:-/etc/ws/guests}"/*/values.yml 2>/dev/null |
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

# routed_out succeeds where the host routes a packet of the guest's to ADDRESS out ikeward0.
routed_out() {
    ip -4 route get "${2%:*}" from "$(address_of "$1")" iif incusbr0 | grep -q ' dev ikeward0 ' || {
        echo "the host routes ${2%:*} from $1 by: $(ip -4 route get "${2%:*}" from "$(address_of "$1")" iif incusbr0 2>&1 | head -n 1)"
        return 1
    }
}

check16() {
    local g p o
    p=$(private_guest)
    [ "$(printf '%s' "$p" | grep -c .)" = 1 ] || {
        fail "16 one guest holds WS_PRIVATE_NETWORK" "found: $(printf '%s' "$p" | tr '\n' ' ')"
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
    [ -z "$git_repo" ] || [ -n "$p" ] || fail "18 a guest holds WS_PRIVATE_NETWORK, for GIT_REPO" "none does"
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
        journalctl -u "ws-forward@$g.service" --since "@$since" -o cat --no-pager >"$log"
        check "18 the journal holds $g's call to the API" has_call "$log" "$g" 'api\.github\.com'
        check "18 the journal holds $g's call to a release's asset" has_call "$log" "$g" '[a-z.-]*githubusercontent\.com'
        check "18 the journal holds $g's call to a blob host" has_call "$log" "$g" 'productionresultssa[0-9]+\.blob\.core\.windows\.net'
        check "18 the journal holds $g's call of git" has_call "$log" "$g" 'github\.com'
        journalctl -u "ws-forward@$g.service" -o cat --no-pager >"$log"
        check "18 the journal of $g's forwarder holds no token" tokenless "$log"
    done
    rm -f -- "$log"
}

main() {
    local arg
    [ $# -gt 0 ] || {
        echo "usage: forward.sh CHECK... [guest=NAME...] [VPN_TCP=ADDRESS:PORT] [VPN_NAME=NAME] [GIT_REPO=URL]" >&2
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
        *=*) ;;
        *)
            echo "forward.sh: no check $arg here" >&2
            return 2
            ;;
        esac
    done
    [ "$fails" -eq 0 ]
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
