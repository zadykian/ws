#!/bin/bash
# The fork cases of exec, through fork and fork exec in ci. They check the directory, the streams
# apart and on a terminal, a binary file, the exit code and a stopped fork's start. Then a detached
# process's scope, the path of a ProxyCommand, and --rm. A trap removes the fork.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

tmp=$(mktemp -d)
trap 'drop e1; rm -rf "$tmp"' EXIT
# in_fork runs fork exec in ci, on the fork $name, with no terminal: its streams are the case's.
# The command fork is fork run, so fork exec goes through ws.
in_fork() { boot incus exec -T ci -- /usr/local/bin/ws ubuntu guest fork exec "$name" -- "$@"; }

must "ci holds the directory of the fork's command" call incus exec ci -- mkdir -p /root/e
must "a command of a new fork starts in its directory" test \
    "$(boot incus exec -T ci -- /usr/local/bin/fork --name e1 --dir /root/e -- pwd 2>/dev/null)" = /root/e
name=$(labelled e1)
must "ci lists the fork with its label" test -n "$name"
must "a command with no terminal keeps stdout and stderr apart" bash -c "$(declare -f in_fork boot); name=$name
    out=\$(in_fork sh -c 'test ! -t 0 || exit 9; echo o; echo e >&2' 2>$tmp/err) && [ \"\$out\" = o ] && [ \"\$(cat $tmp/err)\" = e ]"
must "a command on a terminal gets one" bash -c "$(declare -f boot); boot incus exec -t ci -- \
    script -qec '/usr/local/bin/ws ubuntu guest fork exec $name -- tty' /dev/null |
    grep -q /dev/pts/"
head -c 1048576 /dev/urandom >"$tmp/in"
must "1 MiB passes through cat whole" bash -c "$(declare -f in_fork boot); name=$name
    in_fork cat <$tmp/in >$tmp/out && cmp $tmp/in $tmp/out"
must "the exit code is the command's" bash -c "$(declare -f in_fork boot); name=$name
    rc=0; in_fork sh -c 'exit 7' || rc=\$?; [ \$rc = 7 ]"
must "the fork stops" call incus stop "$name"
must "an exec starts a stopped fork" bash -c "$(declare -f in_fork boot); name=$name
    in_fork true && incus list '^$name\$' --format csv --columns s | grep -qx RUNNING"
must "a command that detaches a process returns" bash -c "$(declare -f in_fork); name=$name
    boot() { timeout 10 \"\$@\"; }; out=\$(in_fork sh -c 'setsid sleep 30 </dev/null >/dev/null 2>&1 & echo ok') &&
    [ \"\$out\" = ok ]"
must "the detached process keeps its scope" bash -c "incus exec $name -- systemctl list-units --type=scope --state=active \
    --plain --no-legend --no-pager 'ws-run-*' | grep -q ws-run-"
must "a ProxyCommand's nc reaches the fork's sshd" bash -c "$(declare -f in_fork boot); name=$name
    [ \"\$(in_fork nc -w 2 127.0.0.1 22 </dev/null | head -c 4)\" = SSH- ]"
before=$(guest_fork list | wc -l)
must "fork --rm leaves no fork" bash -c "$(declare -f boot guest_fork call)
    boot incus exec ci -- /usr/local/bin/fork --rm -- true && [ \"\$(guest_fork list | wc -l)\" = $before ]"
