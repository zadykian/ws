#!/bin/bash
# The real Mac's checks of ikeward's switch: trials 12 to 14. Run as the Mac's user, as
# `ikeward.sh TRIAL [ARG...]`, where the page, macos/checks/README.md, says which step by hand comes
# before each call. It changes nothing: it reads ws's status, and sudo reads ikeward's own.
set -uo pipefail

dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=macos/checks/lib.sh
. "$dir/lib.sh"

# run holds what install may leave. Tests move it.
run=${WS_RUN:-/var/run}
# resolver holds the names' files. Tests move it, as they move run.
resolver=${WS_RESOLVER:-/etc/resolver}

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

# check12 booted reads the Mac after the reboot, and `off` reads it after ws's off.
check12() {
    case ${1:-} in
    booted)
        check "12 ikeward is not on" status_not 0
        [ -z "$(named_files)" ] || check "12 status exits 1, as names' files stand" status_is 1
        info "12 names' files of ikeward that stand: $(named_files | tr '\n' ' ')"
        ;;
    off)
        check "12 ikeward is off" status_is 5
        check "12 no names' file names ikeward" no_names
        ;;
    *)
        echo "usage: ikeward.sh 12 booted | 12 off" >&2
        exit 2
        ;;
    esac
}

check13() {
    check "13 /var/run holds no file of the install" no_run_files
    check "13 ikeward's directory is root's" test "$(sudo stat -f %Su /etc/ikeward 2>&1)" = root
    check "13 ikeward is installed and off" status_is 5
    info "13 /etc/ikeward holds: $(sudo ls /etc/ikeward 2>&1 | tr '\n' ' ')"
}

# check14 reads the sudo ticket first: ws's status calls sudo, and would leave one.
check14() {
    check "14 setup's run called no sudo" no_sudo_ticket
    check "14 ikeward is on" status_is 0
    check "14 setup's plan exits 0" plan_zero
    check "14 mise's status finds nothing missing" status_zero
}

main() {
    local arg=${1:-}
    [ $# -gt 0 ] && shift
    case $arg in
    12) check12 "$@" ;;
    13) check13 ;;
    14) check14 ;;
    *)
        echo "usage: ikeward.sh TRIAL [ARG...], TRIAL one of 12 to 14" >&2
        exit 2
        ;;
    esac
    finish
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
