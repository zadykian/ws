#!/bin/sh
# The real machine's checks that run from the Mac, as its user: ubuntu/checks/README.md. Run as
#
#   mac.sh 4 GUEST.NAME...
#   mac.sh 22 GUEST FORK
#
# Check 4 takes each guest as ssh knows it, and reads its fail2ban's sshd jail. Check 22 logs in to
# a running fork of GUEST by the ProxyCommand through its guest, which the fork's page gives, and
# forwards a port to it. It prints a line a check, ok or FAIL, and exits 1 where any fails. It
# changes nothing.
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

jail_up() { ssh -o BatchMode=yes "$1" "fail2ban-client status sshd" | grep -q 'Currently banned'; }

check4() {
    [ $# -gt 0 ] || {
        echo "mac.sh 4 needs GUEST.NAME" >&2
        exit 2
    }
    for g in "$@"; do
        check "4 fail2ban of $g runs its sshd jail" jail_up "$g"
    done
}

# fork_ssh runs the command in the fork, by ssh through a ProxyCommand that runs nc in the fork by
# its guest. A fork's host keys are new, so they go to a file of this run alone.
fork_ssh() {
    ssh -o BatchMode=yes -o ConnectTimeout=15 -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile="$known" \
        -o "ProxyCommand=ssh $1 ws ubuntu guest fork exec $2 -- nc 127.0.0.1 22" -l root "$2" "$3"
}

# named_by_host succeeds where the fork answers with its own name as its host name.
named_by_host() { [ "$(fork_ssh "$1" "$2" hostname)" = "$2" ]; }

# banner succeeds where the local port answers with sshd's banner. ssh accepts on the port before it
# opens the channel to the fork, so a bare connect proves no forward.
banner() { [ "$(nc -w 2 127.0.0.1 47022 </dev/null | head -c 4)" = SSH- ]; }

# forwarded succeeds where ssh -L opens a local port that reaches the fork's sshd.
# The port must be free first, as another listener on it would answer for ssh.
forwarded() {
    ! nc -z -w 2 127.0.0.1 47022 || {
        echo "127.0.0.1:47022 has a listener before ssh starts"
        return 1
    }
    ssh -N -o BatchMode=yes -o ExitOnForwardFailure=yes -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile="$known" \
        -o "ProxyCommand=ssh $1 ws ubuntu guest fork exec $2 -- nc 127.0.0.1 22" -l root -L 127.0.0.1:47022:127.0.0.1:22 "$2" &
    tunnel=$!
    for _ in 1 2 3 4 5 6 7 8 9 10; do
        banner && break
        sleep 1
    done
    banner
    status=$?
    kill "$tunnel" 2>/dev/null
    return $status
}

check22() {
    [ $# -eq 2 ] || {
        echo "mac.sh 22 needs GUEST FORK" >&2
        exit 2
    }
    known=$(mktemp)
    trap 'rm -f "$known"' EXIT
    check "22 ssh reaches $2 through $1" named_by_host "$1" "$2"
    check "22 ssh -L reaches the sshd of $2" forwarded "$1" "$2"
}

case ${1:-} in
4)
    shift
    check4 "$@"
    ;;
22)
    shift
    check22 "$@"
    ;;
*)
    echo "usage: mac.sh 4 GUEST.NAME... | mac.sh 22 GUEST FORK" >&2
    exit 2
    ;;
esac
[ "$fails" -eq 0 ]
