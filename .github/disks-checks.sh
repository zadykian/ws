#!/bin/bash
# The host job's cases of the disks role, as root after the guests' cases. The runner is a virtual
# machine, so smartd's unit skips itself, and the guests were made in this job, so each is under
# two days old. See .github/workflows/README.md#the-host-job and ubuntu/roles/disks/README.md.
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

ws=/usr/local/bin/ws
# read_says passes where the read $1 of ws ubuntu host disks passes and prints a line whole that
# each of $2... matches, as extended regexps.
read_says() {
    local out pattern
    out=$("$ws" ubuntu host disks "$1") || return 1
    for pattern in "${@:2}"; do
        grep -qxE -- "$pattern" <<<"$out" || return 1
    done
}
must "smartd's unit skips itself on the runner, a virtual machine" \
    test "$(systemctl show -P ConditionResult smartmontools.service)" = no
must "smartd sends each warning by ws's hook" grep -qF -- '-M exec /usr/local/sbin/ws-smartd-notify' /etc/smartd.conf
must "ws-smartd-notify is root's, at 0755" test "$(stat -c '%U %a' /usr/local/sbin/ws-smartd-notify)" = "root 755"
must "disks smart passes with the skip's note" read_says smart "smartd's unit is skipped, as on a virtual machine"
must "disks space passes, the root's floor read from the values" read_says space \
    "/ keeps [0-9]+% free, at least WS_DISKS_ROOT_FREE_PERCENT's 5%" "space: each keeps its floor"
must "disks snapshots passes, as the guests are new" read_says snapshots "snapshots: the list's 2 guests each hold a fresh one"
must "zpool reads the pool healthy" bash -c "zpool status -x ws | grep -qxF \"pool 'ws' is healthy\""
