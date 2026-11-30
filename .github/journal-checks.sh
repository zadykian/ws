#!/bin/bash
# The host job's cases of the journal, as root on the host and in the guest ci
# (.github/workflows/host.md). journald forwards nothing to rsyslog, and drops each UNIT's lines
# with a token's shape. Run as
#
#   journal-checks.sh UNIT...
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

# The last ForwardToSyslog of journald's config is base's no. A line that logger sends now stays
# out of rsyslog's file (ubuntu/roles/base/README.md#the-journal).
journald_forward() {
    local last mark
    last=$(systemd-analyze cat-config systemd/journald.conf | grep -E '^[[:space:]]*ForwardToSyslog=' | tail -n 1)
    mark=ws-journal-$(cut -c 1-8 /proc/sys/kernel/random/uuid)
    logger -p user.info -t ws-journal "$mark"
    sleep 2
    echo "last: $last"
    [ "$last" = ForwardToSyslog=no ] && ! grep -qsF "$mark" /var/log/syslog
}
must "journald forwards nothing to rsyslog" journald_forward

# journald drops a unit's lines with each shape of the collector's drop-in, tokens.conf
# (ubuntu/roles/otelcol/README.md#the-tokens-shapes).
filters() {
    local patterns shape
    patterns=$(systemctl show --value -p LogFilterPatterns "$1")
    echo "$1: $patterns"
    for shape in 'gh[oprsu]_[A-Za-z0-9]{36,}' github_pat_ sk-ant- AGE-SECRET-KEY-1 'PRIVATE KEY'; do
        grep -qF -- "$shape" <<<"$patterns" || return 1
    done
}
for unit in "$@"; do
    must "journald drops $unit's lines with a token's shape" filters "$unit"
done
