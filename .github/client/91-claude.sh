#!/bin/bash
# claude's held keys and choices, merged into ~/.claude/settings.json with no claude on the runner.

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
exit "$status"
