#!/bin/bash
# The fork cases of the idle sweep, of start and stop, and of the host's ws in a fork. ci's forks
# run with WS_FORKS idle and keep at a minute. A clean idle fork goes, one with work stops, and a
# detached process keeps one up. A trap removes the forks and restores the values.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

values=/etc/ws/values.yml
tmp=$(mktemp -d)
cp "$values" "$tmp/values.yml"

# gone removes ci's fork of each label, with its subtree and its work, or by Incus where that fails.
gone() {
    local label name
    for label in "$@"; do
        name=$(labelled "$label") || continue
        [ -n "$name" ] || continue
        boot incus exec ci -- /usr/local/bin/ws ubuntu guest fork remove --force --tree "$name" >/dev/null 2>&1 ||
            incus delete --force "$name" >/dev/null 2>&1 || true
    done
}
# restore puts the values back, and the service reads them.
restore() { cp "$tmp/values.yml" "$values" && host_forks reload >/dev/null; }
trap 'gone i1 i2 i3 i4; restore || true; rm -rf "$tmp"' EXIT

# made makes ci's fork of the label $1 for /root/guard, runs the rest there, and prints its name.
# What the fork prints goes to the log, so a failed create shows why.
made() { boot incus exec ci -- /usr/local/bin/fork --name "$1" --dir /root/guard -- "${@:2}" >&2 && labelled "$1"; }
# state prints the instance's state, RUNNING or STOPPED, or nothing where Incus holds none.
state() { incus list "^$1\$" --format csv --columns s; }
is() { [ "$(state "$1")" = "$2" ]; }
absent() {
    local s
    s=$(state "$1") && [ -z "$s" ]
}
# within runs a command every 5 seconds until it passes, for at most $1 seconds.
within() {
    local end=$((SECONDS + $1))
    shift
    until "$@"; do
        [ "$SECONDS" -lt "$end" ] || return 1
        sleep 5
    done
}
# same_ws says whether the fork's ws is the host's, by their SHA-256.
same_ws() {
    [ "$(incus exec "$1" -- sha256sum /usr/local/bin/ws | cut -d ' ' -f 1)" = "$(sha256sum </usr/local/bin/ws | cut -d ' ' -f 1)" ]
}
# guest_rc runs ws's fork command in ci off a terminal, keeps its stderr in $tmp/err, and prints
# its exit code.
guest_rc() {
    local rc=0
    call incus exec -T ci -- /usr/local/bin/ws ubuntu guest fork "$@" </dev/null 2>"$tmp/err" >/dev/null || rc=$?
    echo "$rc"
}
# plan_clean says whether the host's plan exits 0 and names no fork a stray.
plan_clean() {
    local out
    out=$(/usr/local/bin/ws ubuntu host setup --plan </dev/null 2>&1) || return 1
    ! grep -q 'is not in WS_INCUS_GUESTS' <<<"$out"
}
# unlisted says whether guests list runs and names no fork $1.
unlisted() {
    local out
    out=$(/usr/local/bin/ws ubuntu host guests list) || return 1
    ! grep -q "^$1\b" <<<"$out"
}

must "ci holds a repository with a tracked file" call incus exec ci -- sh -c \
    'mkdir -p /root/guard && cd /root/guard && git init -q && echo a >tracked && git add tracked &&
    git -c user.name=ci -c user.email=ci@ci.invalid commit -q -m one'
must "WS_FORKS idle and keep turn to a minute" sed -i 's/idle: 30m, keep: 1d/idle: 1m, keep: 1m/' "$values"
must "the values hold a minute" grep -q 'idle: 1m, keep: 1m' "$values"
must "the service reads them" host_forks reload
must "the service holds them" host_forks reload --check

i1=$(made i1 true)
i2=$(made i2 sh -c 'echo z >>tracked')
i3=$(made i3 sh -c 'setsid sleep 600 </dev/null >/dev/null 2>&1 & echo ok')
made3=$SECONDS
must "ci lists the three forks" bash -c "[ -n '$i1' ] && [ -n '$i2' ] && [ -n '$i3' ]"
must "the clean idle fork goes within 3 minutes" within 180 absent "$i1"
must "the idle fork with work stops within 3 minutes" within 180 is "$i2" STOPPED
must "fork remove refuses it, with exit 3" test "$(guest_rc remove "$i2")" = 3
# The detached process's scope keeps i3 up past two idles and their sweeps.
sleep $((150 - (SECONDS - made3) > 0 ? 150 - (SECONDS - made3) : 0))
must "the fork with a detached process still runs" is "$i3" RUNNING

must "i3's ws turns to another" call incus exec "$i3" -- cp /bin/true /usr/local/bin/ws
must "a reload pushes the host's ws into the running fork" host_forks reload
must "i3 holds the host's ws again" same_ws "$i3"
must "stopped i2's ws turns to another" call incus file push /bin/true "$i2/usr/local/bin/ws"
must "fork start starts i2" boot incus exec ci -- /usr/local/bin/ws ubuntu guest fork start "$i2"
must "i2 holds the host's ws after its start" same_ws "$i2"
must "fork stop stops i2, where nothing runs" call incus exec ci -- /usr/local/bin/ws ubuntu guest fork stop "$i2"

must "fork stop off a terminal refuses i3, with exit 4" test "$(guest_rc stop "$i3")" = 4
must "the refusal names --force" grep -q -- --force "$tmp/err"
must "fork stop --force stops it" call incus exec ci -- /usr/local/bin/ws ubuntu guest fork stop --force "$i3"
must "i3 is stopped" is "$i3" STOPPED
stopped3=$SECONDS

sleep $((70 - (SECONDS - stopped3) > 0 ? 70 - (SECONDS - stopped3) : 0))
must "the prune runs past keep" host_forks prune
must "the prune removed i3, clean past keep" absent "$i3"
must "the prune kept i2, which holds work" is "$i2" STOPPED

must "WS_FORKS goes back" restore
i4=$(made i4 true)
must "i4 runs beside stopped i2" is "$i4" RUNNING
must "the plan exits 0 and names no fork a stray" plan_clean
must "guests list names no fork" unlisted "$i2"
must "guests list names no running fork" unlisted "$i4"
