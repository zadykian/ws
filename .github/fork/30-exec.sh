#!/bin/bash
# The fork cases of exec, through fork and fork exec in ci. They check the directory, the streams
# apart and on a terminal, a binary file, the exit code and a stopped fork's start. Then a detached
# process's scope, the path of a ProxyCommand, and --rm. A trap removes the fork.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

tmp=$(mktemp -d)
trap 'drop e1; rm -rf "$tmp"' EXIT
# in_fork runs fork exec in ci, on the fork $1, with no terminal: its streams are the case's.
# The command fork is fork run, so fork exec goes through ws. The probes take the fork as $1 too,
# as must's local name hides the case's.
in_fork() { boot incus exec -T ci -- /usr/local/bin/ws ubuntu guest fork exec "$1" -- "${@:2}"; }
# apart holds where a command with no terminal writes o to stdout alone and e to stderr alone.
apart() {
    local out
    out=$(in_fork "$1" sh -c 'test ! -t 0 || exit 9; echo o; echo e >&2' 2>"$tmp/err") &&
        [ "$out" = o ] && [ "$(cat "$tmp/err")" = e ]
}
# on_terminal holds where a command that ci runs on a terminal gets one.
on_terminal() {
    local out
    out=$(boot incus exec -t ci -- script -qec "/usr/local/bin/ws ubuntu guest fork exec $1 -- tty" /dev/null)
    grep -q /dev/pts/ <<<"$out"
}
# whole holds where $tmp/in passes through cat unchanged.
whole() { in_fork "$1" cat <"$tmp/in" >"$tmp/out" && cmp "$tmp/in" "$tmp/out"; }
# started holds where an exec runs in the stopped fork and leaves it running.
started() { in_fork "$1" true && [ "$(incus list "^$1\$" --format csv --columns s)" = RUNNING ]; }
# detached holds where a command that detaches a process returns within 10 seconds.
detached() {
    local out
    out=$(timeout 10 incus exec -T ci -- /usr/local/bin/ws ubuntu guest fork exec "$1" -- \
        sh -c 'setsid sleep 30 </dev/null >/dev/null 2>&1 & echo ok') && [ "$out" = ok ]
}
# scoped holds where the fork runs an active scope of ws-run.
scoped() {
    local out
    out=$(incus exec "$1" -- systemctl list-units --type=scope --state=active --plain --no-legend \
        --no-pager 'ws-run-*') && grep -q ws-run- <<<"$out"
}
# banner holds where nc in the fork, as a ProxyCommand runs it, reads sshd's banner.
banner() { [ "$(in_fork "$1" nc -w 2 127.0.0.1 22 </dev/null | head -c 4)" = SSH- ]; }

must "ci holds the directory of the fork's command" call incus exec ci -- mkdir -p /root/e
must "a command of a new fork starts in its directory" test \
    "$(boot incus exec -T ci -- /usr/local/bin/fork --label e1 --dir /root/e -- pwd 2>/dev/null)" = /root/e
name=$(labelled e1)
must "ci lists the fork with its label" test -n "$name"
must "a command with no terminal keeps stdout and stderr apart" apart "$name"
must "a command on a terminal gets one" on_terminal "$name"
head -c 1048576 /dev/urandom >"$tmp/in"
must "1 MiB passes through cat whole" whole "$name"
must "the exit code is the command's" exits 7 in_fork "$name" sh -c 'exit 7'
must "the fork stops" call incus stop "$name"
must "an exec starts a stopped fork" started "$name"
must "a command that detaches a process returns" detached "$name"
must "the detached process keeps its scope" scoped "$name"
must "a ProxyCommand's nc reaches the fork's sshd" banner "$name"
before=$(guest_fork list | wc -l)
must "fork --rm runs true" boot incus exec ci -- /usr/local/bin/fork --rm -- true
must "fork --rm leaves no fork" ci_lists "$before"
