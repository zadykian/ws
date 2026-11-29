#!/bin/bash
# The host job's cases for the places that keep text: bash's history, claude's files and the
# journal. Each must keep no line with a token's shape. guest-checks.sh runs it as root in the
# guest ci, after setup (.github/workflows/host.md).
set -euo pipefail

fail() {
    echo "::error::$*"
    exit 1
}

must() {
    local name=$1
    shift
    "$@" || fail "$name"
    echo "ok: $name"
}

# root's ~/.bashrc, through /etc/ws/bashrc, keeps a line with a token's shape out of the history.
# It keeps the line after it in (ubuntu/roles/shell/README.md#the-history).
history_clean() {
    local dir token
    dir=$(mktemp -d)
    token=ghp_$(tr -d - </proc/sys/kernel/random/uuid | cut -c 1-32)abcd
    printf '%s\n' "echo $token >/dev/null" "cat <<EOF >/dev/null" "${token}b" EOF \
        'echo kept >/dev/null' exit |
        HISTFILE=$dir/history bash -i >/dev/null 2>&1 || true
    ! grep -qF "$token" "$dir/history" && grep -qxF 'echo kept >/dev/null' "$dir/history"
}
must "bash's history keeps no line with a token's shape" history_clean

# claude keeps a session's transcript 14 days. A daily timer runs the history command, which exits
# 0 where no history file is there yet (ubuntu/roles/claude/README.md#what-claude-keeps).
cleanup_days() {
    python3 -c 'import json, sys; sys.exit(json.load(open(sys.argv[1])).get("cleanupPeriodDays") != 14)' \
        /root/.claude/settings.json
}
must "claude's settings hold cleanupPeriodDays at 14" cleanup_days
must "the history timer is enabled and waits" systemctl is-active --quiet ws-claude-history.timer
must "the history service runs" systemctl start ws-claude-history.service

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

# journald drops the collector's lines with a token's shape, by the drop-in's patterns.
collector_filter() {
    local patterns
    patterns=$(systemctl show --value -p LogFilterPatterns otelcol-contrib.service)
    echo "$patterns"
    grep -qF 'AGE-SECRET-KEY-1' <<<"$patterns" && grep -qF 'PRIVATE KEY' <<<"$patterns"
}
must "journald filters the collector's lines with a token's shape" collector_filter
