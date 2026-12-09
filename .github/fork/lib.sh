# shellcheck shell=bash
# What the fork cases share, which each NN-*.sh sources and never runs: the must of
# case-checks.sh and the bound, 60 seconds, on each call.

# shellcheck disable=SC2154 # the functions at the end read label, fork and tmp, which a case sets

# shellcheck source=.github/case-checks.sh
. "$(dirname "${BASH_SOURCE[0]}")/../case-checks.sh"

# call runs a command for at most 60 seconds, so that a service that hangs fails the case.
call() { timeout 60 "$@"; }
# guest_fork runs ws's fork command in ci.
guest_fork() { call incus exec ci -- /usr/local/bin/ws ubuntu guest fork "$@"; }
# host_forks runs ws's forks command on the host.
host_forks() { call /usr/local/bin/ws ubuntu host forks "$@"; }
# host_plan runs the host's plan, which exits 0 where nothing is to do. It runs the tree in place,
# as host-checks.sh does: the tree's build names no release for setup to fetch.
host_plan() { /usr/local/bin/ws ubuntu host setup --in-place --plan </dev/null; }
# device_is INSTANCE DEVICE KEY VALUE... holds where each key of the instance's device has the
# value beside it.
device_is() {
    local at=$1 device=$2
    shift 2
    while [ $# -gt 1 ]; do
        [ "$(incus config device get "$at" "$device" "$1")" = "$2" ] || return 1
        shift 2
    done
}
# boot bounds a call that starts a fork, whose boot and cloud-init take longer than a call.
boot() { timeout 900 "$@"; }
# ci_lists holds where ci lists $1 forks.
ci_lists() { [ "$(guest_fork list | wc -l)" = "$1" ]; }
# labelled prints the name of ci's fork that holds the label $1, by ci's list.
labelled() { guest_fork list | awk -v label="$1" '$3 == label { print $1 }'; }
# drop removes ci's fork of each label, with its subtree and its work, through the service, or by
# Incus where that fails. A fork that is stopped is not started for it.
drop() {
    local label name
    for label in "$@"; do
        name=$(labelled "$label") || continue
        [ -n "$name" ] || continue
        boot incus exec ci -- /usr/local/bin/ws ubuntu guest fork remove --force --tree "$name" >/dev/null 2>&1 ||
            purge "$name" "$(guest_fork list 2>/dev/null)"
    done
}
# purge deletes the fork $1 by Incus after its forks, the deepest first, by the parents of ci's list
# $2. Incus deletes no fork's forks with it.
purge() {
    local child children
    mapfile -t children < <(awk -v parent="$1" '$2 == parent { print $1 }' <<<"$2")
    for child in "${children[@]}"; do
        purge "$child" "$2"
    done
    incus delete --force "$1" >/dev/null 2>&1 || true
}
# rex_ci runs rex in ci as root with no session's env: Rex finds root's socket by the uid.
rex_ci() { call incus exec ci -- env -i HOME=/root PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin rex "$@"; }
# stand_in [-r PROJECT] [-w] puts a claude of no login in ci, which a fork clones. It prints a line and
# appends it to /root/stand-in.log. The line holds host, directory, REX_AUTOSTART, arguments and id.
# With -r it opens the transcript PROJECT/ID.jsonl under ci's projects, and runs the SessionStart
# hook's command as claude does. With -w it waits up to 10 minutes for /root/stand-in.stop, and
# without, it exits with the hook's code, which case 92's steps read.
stand_in() {
    local project='' hold=''
    while [ $# -gt 0 ]; do
        case $1 in
        -r) project=$2 && shift ;;
        -w) hold=1 ;;
        esac
        shift
    done
    {
        printf '#!/bin/sh\nproject=%s hold=%s\n' "$project" "$hold"
        cat <<'SH'
id= rc=0
[ "$1" = --resume ] && id=$2
[ -n "$id" ] || id=$(cat /proc/sys/kernel/random/uuid)
if [ -n "$project" ]; then
    mkdir -p "/root/.claude/projects/$project"
    : >>"/root/.claude/projects/$project/$id.jsonl"
    printf '{"session_id":"%s","cwd":"%s","source":"startup"}' "$id" "$(pwd -P)" |
        /usr/local/bin/ws ubuntu guest claude record || rc=$?
fi
printf 'host=%s pwd=%s auto=%s args=%s id=%s\n' "$(hostname)" "$(pwd -P)" "${REX_AUTOSTART-unset}" "$*" "$id" |
    tee -a /root/stand-in.log
[ -n "$hold" ] || exit "$rc"
for _ in $(seq 300); do
    [ -e /root/stand-in.stop ] && exit 0
    sleep 2
done
SH
    } | call incus exec ci -- sh -c 'cat >/usr/local/bin/claude && chmod 755 /usr/local/bin/claude'
}
# drop_stand_in takes the stand-in and its log out of ci, whose later forks would clone the log.
drop_stand_in() { call incus exec ci -- rm -f /usr/local/bin/claude /root/stand-in.log || true; }
# The functions of the cases that start a session over the stand-in (93, 94) read the case's globals
# label, fork and tmp, and their callers set them.
# launched runs the Rex action, with the arguments given, and sets label to the label it prints.
launched() { label=$(rex_ci "do" ws_forked_claude "$@" --json | tr -d '"'); }
# forked sets fork to the name of the fork that holds the label, not name: must's local name
# would hide a global one.
forked() { fork=$(labelled "$label") && [ -n "$fork" ]; }
# log prints the stand-in's log in the fork $1.
log() { guest_fork exec "$1" -- cat /root/stand-in.log; }
logged() { log "$fork" >"$tmp/log" 2>/dev/null && [ -s "$tmp/log" ]; }
# removed fails where the list fails, which would show no fork too.
removed() {
    guest_fork list >"$tmp/list" 2>/dev/null &&
        ! awk -v label="$label" '$3 == label { found = 1 } END { exit !found }' "$tmp/list"
}
# unlabelled holds where the pane has dropped its fork label, as the line's tail renames it.
unlabelled() {
    rex_ci block ls -s "$label" --json >"$tmp/blocks" &&
        ! grep -qF "fork:$label" "$tmp/blocks" && grep -qF '"shell"' "$tmp/blocks"
}
