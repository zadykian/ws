#!/bin/bash
# The fork cases of the mark that a create leaves, and of Rex's units that it keeps off. ci makes
# the fork m1, and m1 makes m2. Each holds /etc/ws/fork with its own name, and m1 runs no Rex server,
# as ci's keeps running. A trap removes m1 with its fork.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

tmp=$(mktemp -d)
trap 'drop m1; rm -rf "$tmp"' EXIT

# in_at runs a command as root in the instance $1, with no session's env: Rex finds root's socket
# by the uid.
in_at() {
    local at=$1
    shift
    call incus exec "$at" -- env -i HOME=/root PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin "$@"
}
# prints holds where a command in the instance $2 prints $1, whatever its exit status.
prints() {
    local want=$1 at=$2 out
    shift 2
    out=$(in_at "$at" "$@" 2>/dev/null) || true
    [ "$out" = "$want" ]
}
# exits holds where a command in the instance $2 exits $1, and keeps its stderr in $tmp/err.
exits() {
    local want=$1 at=$2 rc=0
    shift 2
    in_at "$at" "$@" >/dev/null 2>"$tmp/err" || rc=$?
    [ "$rc" = "$want" ]
}
# settled holds where root's manager in the instance $1 has started its units.
settled() {
    local state
    state=$(in_at "$1" systemctl --user -M root@ is-system-running 2>/dev/null) || true
    [ "$state" = running ] || [ "$state" = degraded ]
}
# manager_up waits up to 2 minutes for it, which lingering starts at the fork's boot.
manager_up() {
    for _ in $(seq 60); do
        settled "$1" && return 0
        sleep 2
    done
    return 1
}
# marked holds where the instance $1 holds /etc/ws/fork with its own name, 0444, root's.
marked() {
    [ "$(in_at "$1" cat /etc/ws/fork)" = "$1" ] && [ "$(in_at "$1" stat -c '%a %U %G' /etc/ws/fork)" = '444 root root' ]
}
# skipped holds where root's systemd in the instance $1 skips the unit $2: the unit stays inactive
# by its condition, and ws's drop-in is read. A condition never checked says no too, with a zero
# timestamp, so the timestamp shows that systemd checked it.
skipped() {
    local at=$1 unit=$2 checked paths
    local -a user=(systemctl --user -M root@)
    prints inactive "$at" "${user[@]}" is-active "$unit" &&
        prints no "$at" "${user[@]}" show --value --property=ConditionResult "$unit" || return 1
    checked=$(in_at "$at" "${user[@]}" show --value --property=ConditionTimestampMonotonic "$unit")
    paths=$(in_at "$at" "${user[@]}" show --value --property=DropInPaths "$unit")
    [[ $checked == [1-9]* && $paths == *ws-fork.conf* ]]
}
# drop_ins holds where ci holds the drop-ins of both of root's Rex units.
drop_ins() {
    in_at ci test -e /root/.config/systemd/user/rex.socket.d/ws-fork.conf &&
        in_at ci test -e /root/.config/systemd/user/rex.service.d/ws-fork.conf
}
# start starts the fork $1 below ci, which waits for its boot.
start() { boot incus exec ci -- /usr/local/bin/ws ubuntu guest fork start "$1" >/dev/null; }
made() { boot incus exec ci -- /usr/local/bin/fork --name m1 -- true >/dev/null; }
must "ci makes its fork m1" made
m1=$(labelled m1)
must "ci lists m1" test -n "$m1"
must "m1 runs" start "$m1"
must "m1 makes a fork m2" boot incus exec ci -- /usr/local/bin/ws ubuntu guest fork exec "$m1" -- \
    /usr/local/bin/fork --name m2 -- true
m2=$(guest_fork list | awk -v parent="$m1" '$2 == parent { print $1 }')
must "ci lists m2 below m1" test -n "$m2"
must "m2 runs" start "$m2"

must "m1 holds the mark with its own name" marked "$m1"
must "m2 holds the mark with its own name, not m1's" marked "$m2"
must "ci holds no mark" exits 1 ci test -e /etc/ws/fork

must "root's manager in m1 starts within 2 minutes" manager_up "$m1"
must "root's rex.socket in m1 is skipped by its condition" skipped "$m1" rex.socket
must "root's rex.socket in m1 stays enabled" prints enabled "$m1" systemctl --user -M root@ is-enabled rex.socket
must "starting root's rex.service in m1 exits 0" in_at "$m1" systemctl --user -M root@ start rex.service
must "root's rex.service in m1 is skipped by its condition" skipped "$m1" rex.service
must "m1 holds no Rex server, and its status exits 1" exits 1 "$m1" rex server status
must "REX_AUTOSTART=0 makes rex ls in m1 exit 4" exits 4 "$m1" env REX_AUTOSTART=0 rex ls
must "its error names the variable" grep -q REX_AUTOSTART "$tmp/err"
must "m1 still holds no server" exits 1 "$m1" rex server status
must "m1 holds no server socket" exits 1 "$m1" test -S /run/user/0/rex/server.sock

must "ci holds both drop-ins" drop_ins
must "a second rex server install in ci exits 0" in_at ci env XDG_RUNTIME_DIR=/run/user/0 rex server install
must "ci still holds both drop-ins" drop_ins
must "ci's rex.socket is active" prints active ci systemctl --user -M root@ is-active rex.socket
must "REX_AUTOSTART=0 makes rex ls in ci exit 0, the unit's server being there" exits 0 ci env REX_AUTOSTART=0 rex ls
must "ci's rex.service is active" prints active ci systemctl --user -M root@ is-active rex.service
must "the host's plan exits 0" host_plan
