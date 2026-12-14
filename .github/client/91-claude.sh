#!/bin/bash
# claude's held keys and choices, merged into ~/.claude/settings.json with no claude on the runner,
# and the rules that each session loads.

set -eo pipefail

status=0
bash .github/claude-settings-checks.sh readonly "$(sysctl -n hw.ncpu)" || {
    echo "::error::~/.claude/settings.json lacks a rule of readonly, a choice, the days or a cap at hw.ncpu"
    status=1
}
jq -e '(.permissions.allow | index("Edit")) == null and .permissions.deny == null' \
    "$HOME/.claude/settings.json" >/dev/null || {
    echo "::error::~/.claude/settings.json holds a rule of developer's: Edit or a deny"
    status=1
}
# The rules that each session loads (macos/roles/claude/README.md#the-rules). ws.md is mise's link
# into the tree, and ws-mac.md is ws's file.
rules=$HOME/.claude/rules mark='Written by github.com/zadykian/ws'
{ [ -L "$rules/ws.md" ] && head -n 1 "$rules/ws.md" | grep -qF "$mark" &&
    head -n 1 "$rules/ws-mac.md" | grep -qF "$mark"; } || {
    echo "::error::~/.claude/rules lacks ws.md as mise's link of ws's file, or ws-mac.md"
    status=1
}
exit "$status"
