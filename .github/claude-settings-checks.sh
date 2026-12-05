#!/bin/bash
# The host job's case of claude's settings, as root in ci, which guest-checks.sh runs
# (.github/workflows/host.md). It exits 0 where the case holds, and puts the file back.
set -euo pipefail

file=/root/.claude/settings.json
files=$(dirname "$0")/../ubuntu/roles/claude/files/settings
saved=$(mktemp)
status=0
cp -p "$file" "$saved"
jq -e --slurpfile set "$files/permissions/read-only.json" --slurpfile choices "$files/choices.json" \
    '($set[0].permissions.allow - (.permissions.allow // [])) == [] and
        (. as $f | $choices[0] | to_entries | all(.value == $f[.key]))' "$file" >/dev/null &&
    jq 'del(.model) | .theme = "light"' "$saved" >"$file" &&
    ws ubuntu guest claude settings </dev/null &&
    ws ubuntu guest claude settings --check </dev/null &&
    jq -e '.model == "opus" and .theme == "light"' "$file" >/dev/null || status=$?
cp -p "$saved" "$file"
rm -f "$saved"
exit "$status"
