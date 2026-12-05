#!/bin/bash
# The host job's case of claude's settings, as root in ci, which guest-checks.sh runs
# (.github/workflows/host.md). It exits 0 where the case holds, and puts the file back.
set -euo pipefail

file=/root/.claude/settings.json
files=$(dirname "$0")/../internal/claudecfg/files/settings
saved=$(mktemp)
status=0
cp -p "$file" "$saved"
# The developer set's rules are there. Each choice, a nested one too, is a path to a value other
# than an object, and both caps on agents are the guest's cores, as nproc counts them. A user's
# value stays, a key the file lacks comes back, a cap goes back to the cores, and env's other keys
# stay.
caps='["CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS","CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS"]'
cores=$(nproc)
jq -e --slurpfile set "$files/permissions/developer.json" --slurpfile choices "$files/choices.json" \
    --argjson caps "$caps" --arg n "$cores" \
    '($set[0].permissions.allow - (.permissions.allow // [])) == [] and
        ($set[0].permissions.deny - (.permissions.deny // [])) == [] and
        ([.env[$caps[]]] | all(. == $n)) and
        (. as $f | $choices[0] as $c | [$c | paths(type != "object")] |
            all(. as $p | ($f | getpath($p)) == ($c | getpath($p))))' "$file" >/dev/null &&
    jq --argjson caps "$caps" --arg other "$((cores + 1))" \
        'del(.model, .worktree) | .theme = "light" | .env[$caps[0]] = $other' "$saved" >"$file" &&
    ws ubuntu guest claude settings </dev/null &&
    ws ubuntu guest claude settings --check </dev/null &&
    jq -e --argjson caps "$caps" --arg n "$cores" --slurpfile old "$saved" \
        '.model == "opus" and .theme == "light" and .worktree.baseRef == "fresh" and
            ([.env[$caps[]]] | all(. == $n)) and
            (.env | del(.[$caps[]])) == ($old[0].env | del(.[$caps[]]))' "$file" >/dev/null || status=$?
cp -p "$saved" "$file"
rm -f "$saved"
exit "$status"
