# shellcheck shell=bash
# What the fork cases share, which each NN-*.sh sources and never runs: the must of
# case-checks.sh and the bound, 60 seconds, on each call.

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
# fork_device is a key of ci's device fork.
fork_device() { incus config device get ci fork "$1"; }
# boot bounds a call that starts a fork, whose boot and cloud-init take longer than a call.
boot() { timeout 900 "$@"; }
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
# stand_in puts a claude of no login in ci, which a fork clones. It logs its host, directory,
# REX_AUTOSTART and arguments to /root/stand-in.log, then waits up to 10 minutes for /root/stand-in.stop.
stand_in() {
    call incus exec ci -- sh -c 'cat >/usr/local/bin/claude && chmod 755 /usr/local/bin/claude' <<'SH'
#!/bin/sh
printf 'host=%s pwd=%s auto=%s args=%s\n' "$(hostname)" "$(pwd -P)" "${REX_AUTOSTART-unset}" "$*" >>/root/stand-in.log
for _ in $(seq 300); do
    [ -e /root/stand-in.stop ] && exit 0
    sleep 2
done
SH
}
# drop_stand_in takes the stand-in out of ci.
drop_stand_in() { call incus exec ci -- rm -f /usr/local/bin/claude || true; }
