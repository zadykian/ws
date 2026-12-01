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

# journald forwards nothing to rsyslog and drops the collector's lines with a token's shape.
"$(dirname "$0")/journal-checks.sh" otelcol-contrib.service
