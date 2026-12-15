#!/bin/bash
# The host job's cases for the places that keep text, run as root in main after setup
# (.github/workflows/README.md#the-host-job).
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

# atuin's database, on the history volume, drops the same lines by its history_filter. The filter
# matches a heredoc's body too, and the line after them stays
# (internal/shellcfg/README.md#the-history). bash runs atuin's hooks with no ble.sh on a pipe.
atuin_clean() {
    local db=/var/lib/ws/history/history.db token kept rows
    # 32 characters, which atuin's own secrets_filter lets pass, so history_filter alone drops it.
    token=ghp_$(tr -d - </proc/sys/kernel/random/uuid)
    kept="echo kept-$(tr -d - </proc/sys/kernel/random/uuid) >/dev/null"
    # A one-line token reaches atuin by ble.sh's hook in a terminal. On a pipe, HISTIGNORE keeps it
    # from atuin's hook, so the case hands it over as ble.sh's hook does.
    ATUIN_SESSION=ws-ci ATUIN_CONFIG_DIR=/etc/ws/atuin ATUIN_DB_PATH=$db \
        /usr/local/bin/atuin history start -- "echo $token >/dev/null" >/dev/null || return
    printf '%s\n' "cat <<EOF >/dev/null" "${token}b" EOF "$kept" exit |
        HISTFILE=/dev/null bash -i >/dev/null 2>&1 || true
    rows=$(python3 -I -c 'import sqlite3, sys
db = sqlite3.connect(sys.argv[1])
held = "select count(*) from history where instr(command, ?) > 0"
print(*(db.execute(held, (text,)).fetchone()[0] for text in sys.argv[2:]))' \
        "$db" "$token" "$kept") && [ "$rows" = "0 1" ]
}
must "atuin's history keeps no line with a token's shape" atuin_clean

# claude keeps a session's transcript for the days that claude-settings-checks.sh checks. A daily
# timer runs the history command, which exits 0 where no history file is there yet
# (ubuntu/roles/claude/README.md#what-claude-keeps).
must "the history timer is enabled and waits" systemctl is-active --quiet ws-claude-history.timer
must "the history service runs" systemctl start ws-claude-history.service

# journald forwards nothing to rsyslog and drops the collector's lines with a token's shape.
"$(dirname "$0")/journal-checks.sh" otelcol-contrib.service
