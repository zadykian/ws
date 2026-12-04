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
