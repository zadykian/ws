#!/bin/bash
# mise bootstrap (28-bootstrap.sh) ran macos/roles/claude's unit as the user, with no claude on the
# runner. ~/.claude/settings.json must hold the read-only set's rules, none of developer's, each
# choice, a nested one too, and cleanupPeriodDays 90. A run after the user's edits must keep their
# values, add back what they dropped, hold the days at 90 and leave --check quiet. The file goes
# back after.

set -eo pipefail

file=$HOME/.claude/settings.json
files=internal/claudecfg/files/settings
saved=$(mktemp)
status=0
cp -p "$file" "$saved"
jq -e --slurpfile set "$files/permissions/read-only.json" --slurpfile choices "$files/choices.json" \
    '($set[0].permissions.allow - (.permissions.allow // [])) == [] and
        (.permissions.allow | index("Edit")) == null and .permissions.deny == null and
        .cleanupPeriodDays == 90 and
        (. as $f | $choices[0] as $c | [$c | paths(type != "object")] |
            all(. as $p | ($f | getpath($p)) == ($c | getpath($p))))' "$file" >/dev/null || {
    echo "::error::$file lacks a rule of read-only or a choice, holds developer's, or keeps other days"
    status=1
}
jq 'del(.model, .worktree) | .theme = "light" | .cleanupPeriodDays = 7' "$saved" >"$file"
ws macos claude settings || {
    echo '::error::ws macos claude settings failed on the edited file'
    status=1
}
if ! out=$(ws macos claude settings --check 2>&1) || [ -n "$out" ]; then
    echo '::error::ws macos claude settings --check is not in sync after a run:'
    printf '%s\n' "$out"
    status=1
fi
jq -e '.model == "opus" and .theme == "light" and .worktree.baseRef == "fresh" and .cleanupPeriodDays == 90' \
    "$file" >/dev/null || {
    echo "::error::the run lost the user's theme, added no model or worktree, or kept other days"
    status=1
}
cp -p "$saved" "$file"
rm -f "$saved"
exit "$status"
