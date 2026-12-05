#!/bin/bash
# mise bootstrap (28-bootstrap.sh) merged claude's held keys and choices into the user's
# ~/.claude/settings.json. It ran macos/roles/claude's unit, with no claude on the runner. The file
# must pass the shared case with the readonly set and hw.ncpu, and hold none of developer's rules.
# The plans after setup show that a second run changes nothing.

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
