#!/bin/bash
# mise bootstrap (28-bootstrap.sh) ran macos/roles/claude's unit as the user, with no claude on the
# runner. ~/.claude/settings.json must hold the read-only set's rules, none of developer's, each
# choice, a nested one too, and cleanupPeriodDays 90. Both caps on agents must be hw.ncpu, the
# count that ws reads. A run after the user's edits must keep their values, add back what they
# dropped, hold the days and the caps and leave --check quiet. The file goes back after.

set -eo pipefail

file=$HOME/.claude/settings.json
files=internal/claudecfg/files/settings
saved=$(mktemp)
status=0
caps='["CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS","CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS"]'
cores=$(sysctl -n hw.ncpu)
cp -p "$file" "$saved"
jq -e --slurpfile set "$files/permissions/read-only.json" --slurpfile choices "$files/choices.json" \
    --argjson caps "$caps" --arg n "$cores" \
    '($set[0].permissions.allow - (.permissions.allow // [])) == [] and
        (.permissions.allow | index("Edit")) == null and .permissions.deny == null and
        .cleanupPeriodDays == 90 and ([.env[$caps[]]] | all(. == $n)) and
        (. as $f | $choices[0] as $c | [$c | paths(type != "object")] |
            all(. as $p | ($f | getpath($p)) == ($c | getpath($p))))' "$file" >/dev/null || {
    echo "::error::$file lacks a rule of read-only or a choice, holds developer's, or other days or caps"
    status=1
}
jq --argjson caps "$caps" --arg other "$((cores + 1))" \
    'del(.model, .worktree) | .theme = "light" | .cleanupPeriodDays = 7 | .env[$caps[1]] = $other' \
    "$saved" >"$file"
ws macos claude settings || {
    echo '::error::ws macos claude settings failed on the edited file'
    status=1
}
if ! out=$(ws macos claude settings --check 2>&1) || [ -n "$out" ]; then
    echo '::error::ws macos claude settings --check is not in sync after a run:'
    printf '%s\n' "$out"
    status=1
fi
jq -e --argjson caps "$caps" --arg n "$cores" \
    '.model == "opus" and .theme == "light" and .worktree.baseRef == "fresh" and .cleanupPeriodDays == 90 and
        ([.env[$caps[]]] | all(. == $n))' "$file" >/dev/null || {
    echo "::error::the run lost the user's theme, added no model or worktree, or kept other days or caps"
    status=1
}
cp -p "$saved" "$file"
rm -f "$saved"
exit "$status"
