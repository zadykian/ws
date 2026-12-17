#!/bin/bash
# The real machine's checks that drive each guest from the host, as root: ubuntu/checks/README.md.
# Run as
#
#   guests.sh CHECK... [guest=NAME...]
#
# CHECK is a check's number on the page. 9 is a container's OTLP in SigNoz. 11 is names and host
# keys. It acts on each guest of the host's list, or on those that guest=NAME names. It pushes
# guest.sh to each guest, runs it with the image of .github/alpine.sh and removes it. It prints a
# line a check, ok or FAIL, and exits 1 where any fails.
set -uo pipefail

fails=0
ws=/usr/local/bin/ws
here=$(cd "$(dirname "$0")" && pwd)
named=()
# shellcheck source=.github/alpine.sh
. "$here/../../.github/alpine.sh"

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

# list prints each guest as name, address and state, tab apart.
list() { "$ws" ubuntu host guests list | awk -F'\t' 'NF == 3'; }

guests() {
    if [ ${#named[@]} -gt 0 ]; then printf '%s\n' "${named[@]}"; else list | cut -f1; fi
}

# run_in pushes guest.sh to the guest, runs it there with the image and the arguments and removes
# it. The exit status is the script's.
run_in() {
    local g=$1 status
    shift
    incus file push "$here/guest.sh" "$g/root/ws-guest-checks.sh" --mode 0700 >/dev/null || {
        echo "FAIL the push of guest.sh failed"
        return 1
    }
    incus exec "$g" -- bash /root/ws-guest-checks.sh image="$image" "$@"
    status=$?
    incus exec "$g" -- rm -f /root/ws-guest-checks.sh
    return $status
}

# drive runs guest.sh in the guest and prints its lines, prefixed with the guest. A run that exits
# non-zero fails the check as a whole, whatever it printed.
drive() {
    local g=$1
    run_in "$@" | sed "s/^\\(ok  \\|FAIL\\) /\\1 [$g] /" || {
        fails=$((fails + 1))
        return 1
    }
}

# logged waits up to a minute for SigNoz's ClickHouse to hold a log whose body is the token, under
# the guest's name as host.name.
logged() {
    local q n
    q="SELECT count() FROM signoz_logs.distributed_logs_v2 WHERE body = 'ws-check-$1' AND resources_string['host.name'] = '$2'"
    for _ in 1 2 3 4 5 6 7 8 9 10 11 12; do
        n=$(docker exec signoz-telemetrystore-clickhouse-0-0 clickhouse-client --query "$q" 2>&1)
        [ "$n" = 1 ] && return 0
        sleep 5
    done
    echo "SigNoz holds $n records of ws-check-$1 under $2"
    return 1
}

check9() {
    local g token
    for g in $(guests); do
        token=$(cut -c 1-8 /proc/sys/kernel/random/uuid)
        drive "$g" 9 "token=$token"
        check "9 SigNoz shows the record under host.name $g" logged "$token" "$g"
    done
}

# key_of prints the fingerprint of a guest's own SSH host key.
key_of() { incus exec "$1" -- ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub | awk '{ print $2 }'; }

check11() {
    local g keys=''
    for g in $(guests); do
        check "11 $g is named $g" bash -c "[ \"\$(incus exec $g -- hostname)\" = $g ]"
        check "11 $g resolves a name" incus exec "$g" -- getent hosts github.com
        keys+="$(key_of "$g")"$'\n'
    done
    [ "$(printf '%s' "$keys" | sort | uniq -d | wc -l)" -eq 0 ] || fail "11 each guest has its own host key" "two guests share one"
}

main() {
    local arg
    [ $# -gt 0 ] || {
        echo "usage: guests.sh CHECK... [guest=NAME...]" >&2
        return 2
    }
    for arg in "$@"; do
        case $arg in
        guest=*) named+=("${arg#*=}") ;;
        esac
    done
    for arg in "$@"; do
        case $arg in
        9) check9 ;;
        11) check11 ;;
        guest=*) ;;
        *)
            echo "guests.sh: no check $arg here" >&2
            return 2
            ;;
        esac
    done
    [ "$fails" -eq 0 ]
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
