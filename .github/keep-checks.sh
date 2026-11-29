#!/bin/bash
# The server job's cases for the places that keep text: bash's history, claude's files and the
# journal. Each must keep no line with a token's shape. server-checks.sh runs it as root, after
# setup (.github/workflows/server.md).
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
