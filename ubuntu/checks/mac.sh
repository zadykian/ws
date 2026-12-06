#!/bin/sh
# The real machine's checks that run from the Mac, as its user: ubuntu/checks/README.md. Run as
#
#   mac.sh 4 GUEST.NAME=ADDRESS...
#
# Check 4 takes each guest as ssh knows it, with its address in the host's slot, 10.99.H.G. It tries
# a login by key through the host, and reads the address that sshd saw in a login straight to
# ADDRESS: a jump shows the host's. Run it at each place the Mac connects from: docked at the
# cable, on the home LAN, and on a phone's hotspot. It prints a
# line a check, ok or FAIL, and exits 1 where any fails. It changes nothing.
set -u

fails=0

pass() { printf 'ok   %s\n' "$1"; }
fail() {
    printf 'FAIL %s: %s\n' "$1" "$2"
    fails=$((fails + 1))
}

# check runs the command and prints ok where it succeeds, else FAIL with the last line it printed.
check() {
    name=$1
    shift
    if out=$("$@" 2>&1); then pass "$name"; else fail "$name" "$(printf '%s' "$out" | tail -n 1)"; fi
}

login() { ssh -o BatchMode=yes -o ConnectTimeout=15 "$1" true; }

# seen_from logs in to the guest $1 straight at address $2, over the subnet route, and checks its
# key under $1, where the jump filed it. It succeeds where sshd saw the tailnet, 100.64.0.0/10:
# a login from the host's address fails it.
seen_from() {
    from=$(ssh -o BatchMode=yes -o ProxyJump=none -o HostName="$2" -o HostKeyAlias="$1" "$1" "journalctl -u ssh -n 200 --no-pager | grep 'Accepted publickey' | tail -n 1" |
        sed -n 's/.* from \([0-9.]*\) port .*/\1/p')
    case $from in
    100.6[4-9].* | 100.[7-9][0-9].* | 100.1[01][0-9].* | 100.12[0-7].*) ;;
    *)
        echo "sshd saw '$from', not a tailnet address"
        return 1
        ;;
    esac
}

jail_up() { ssh -o BatchMode=yes "$1" "fail2ban-client status sshd" | grep -q 'Currently banned'; }

check4() {
    [ $# -gt 0 ] || {
        echo "mac.sh 4 needs GUEST.NAME=ADDRESS" >&2
        exit 2
    }
    for arg in "$@"; do
        g=${arg%%=*}
        addr=${arg#*=}
        [ "$g" != "$arg" ] && [ -n "$addr" ] || {
            echo "mac.sh 4 needs GUEST.NAME=ADDRESS, not '$arg'" >&2
            exit 2
        }
        check "4 ssh logs in to $g by key" login "$g"
        check "4 sshd of $g saw a tailnet address" seen_from "$g" "$addr"
        check "4 fail2ban of $g runs its sshd jail" jail_up "$g"
    done
}

case ${1:-} in
4)
    shift
    check4 "$@"
    ;;
*)
    echo "usage: mac.sh 4 GUEST.NAME=ADDRESS..." >&2
    exit 2
    ;;
esac
[ "$fails" -eq 0 ]
