#!/bin/bash
# The real Mac's checks of macOS's own VPN client: trials 12 to 14. Run as the Mac's user, as
# `vpn.sh TRIAL [ARG...]`, where the page, macos/checks/README.md, says which step by hand comes
# before each call. It changes nothing: it reads ws's status, the profiles and the resolvers.
set -uo pipefail

dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=macos/checks/lib.sh
. "$dir/lib.sh"

# files is the directory where install writes the profile. Tests move it.
files=${WS_VPN_FILES:-${TMPDIR:-/tmp}/ws-vpn}

# status_is CODE succeeds where ws macos vpn status exits with CODE and names a profile's VPN.
status_is() {
    local code=0 out
    out=$("$ws" macos vpn status 2>&1) || code=$?
    [ "$code" -eq "$1" ] || {
        echo "ws macos vpn status exits $code, not $1"
        return 1
    }
    grep -q '^the VPN "ws ' <<<"$out" || {
        echo "ws macos vpn status names no profile's VPN: $(head -n 1 <<<"$out")"
        return 1
    }
}

# no_profile succeeds where ws macos vpn status exits 5 and finds no profile.
no_profile() {
    local code=0 out
    out=$("$ws" macos vpn status 2>&1) || code=$?
    if [ "$code" -ne 5 ] || ! grep -q '^no VPN profile of ws stands' <<<"$out"; then
        echo "ws macos vpn status exits $code, not 5 with no profile: $(head -n 1 <<<"$out")"
        return 1
    fi
}

# no_files succeeds where install left no directory of the profile.
no_files() {
    [ ! -e "$files" ] || {
        echo "install left $files"
        return 1
    }
}

# resolves DOMAIN succeeds where macOS has a resolver for DOMAIN, as the profile's split DNS sets.
resolves() { scutil --dns | awk -v d="$1" '$1 == "domain" && $3 == d { found = 1 } END { exit !found }'; }

# no_resolver DOMAIN succeeds where macOS has none for DOMAIN.
no_resolver() {
    ! resolves "$1" || {
        echo "scutil --dns still lists a resolver for $1"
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

# check12 reads the Mac after install, and check12 off after a refused install under WS_VPN: false.
check12() {
    if [ "${1:-}" = off ]; then
        check "12 install left no file of the profile" no_files
        check "12 no profile stands under WS_VPN: false" no_profile
        return
    fi
    check "12 install left no file of the profile" no_files
    check "12 the VPN is installed and off" status_is 5
    info "12 profiles: $(profiles list 2>&1 | grep -Fw ws.vpn | tr '\n' ' ')"
    info "12 services: $(scutil --nc list 2>&1 | grep -F '"ws ' | tr '\n' ' ')"
}

# check13 on DOMAIN reads the Mac after ws's on, and off DOMAIN after ws's off, DOMAIN one of
# WS_VPN_DOMAINS.
check13() {
    local domain=${2:-}
    if [ -z "$domain" ]; then
        echo "usage: vpn.sh 13 on DOMAIN | 13 off DOMAIN" >&2
        exit 2
    fi
    case ${1:-} in
    on)
        check "13 the VPN is on" status_is 0
        check "13 macOS resolves $domain by the VPN's resolver" resolves "$domain"
        ;;
    off)
        check "13 the VPN is off" status_is 5
        check "13 no resolver for $domain stands" no_resolver "$domain"
        ;;
    *)
        echo "usage: vpn.sh 13 on DOMAIN | 13 off DOMAIN" >&2
        exit 2
        ;;
    esac
}

# check14 reads the sudo ticket first, as a sudo of the checks would leave one.
check14() {
    check "14 setup's run called no sudo" no_sudo_ticket
    check "14 the VPN is on" status_is 0
    check "14 setup's plan exits 0" plan_zero
    check "14 mise's status finds nothing missing" status_zero
}

main() {
    local arg=${1:-}
    [ $# -gt 0 ] && shift
    case $arg in
    12) check12 "$@" ;;
    13) check13 "$@" ;;
    14) check14 ;;
    *)
        echo "usage: vpn.sh TRIAL [ARG...], TRIAL one of 12 to 14" >&2
        exit 2
        ;;
    esac
    finish
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
