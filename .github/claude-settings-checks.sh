#!/bin/bash
# The host job's case of claude's settings, as root in ci, which guest-checks.sh runs
# (.github/workflows/host.md). It exits 0 where the case holds, and puts the file back.
set -euo pipefail

file=/root/.claude/settings.json
files=$(dirname "$0")/../ubuntu/roles/claude/files/settings
saved=$(mktemp)
status=0
cp -p "$file" "$saved"
# The developer set's rules are there. Each choice, a nested one too, is a path to a value other
# than an object. A user's value stays, in env too, beside the telemetry's keys, and a key the file
# lacks comes back.
mine=CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS
jq -e --slurpfile set "$files/permissions/developer.json" --slurpfile choices "$files/choices.json" \
    '($set[0].permissions.allow - (.permissions.allow // [])) == [] and
        ($set[0].permissions.deny - (.permissions.deny // [])) == [] and
        (. as $f | $choices[0] as $c | [$c | paths(type != "object")] |
            all(. as $p | ($f | getpath($p)) == ($c | getpath($p))))' "$file" >/dev/null &&
    jq --arg k "$mine" 'del(.model, .worktree) | .theme = "light" | .env[$k] = "4"' "$saved" >"$file" &&
    ws ubuntu guest claude settings </dev/null &&
    ws ubuntu guest claude settings --check </dev/null &&
    jq -e --arg k "$mine" --slurpfile old "$saved" \
        '.model == "opus" and .theme == "light" and .worktree.baseRef == "fresh" and .env[$k] == "4" and
            (.env | del(.[$k])) == ($old[0].env | del(.[$k]))' "$file" >/dev/null || status=$?
cp -p "$saved" "$file"
rm -f "$saved"
exit "$status"
