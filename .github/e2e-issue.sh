#!/bin/bash
# Opens, comments on or closes the one issue labelled e2e, as a run of e2e.yml on main ends.
# workflows/e2e-issue.yml names the run by RUN_ID, RUN_NUMBER, RUN_ATTEMPT, RUN_URL and CONCLUSION.
# The issue is public, so it never holds a commit's, a branch's or a person's text.
set -euo pipefail

# The REST list shows an issue once opened, where `gh issue list --label` asks the search index,
# which lags. An issue that a person labelled e2e is not the workflow's to close.
issue=$(gh api "repos/$GH_REPO/issues?labels=e2e&state=open&per_page=100" \
    --jq '[.[] | select(.user.login == "github-actions[bot]") | .number][0] // empty')
run="Run [$RUN_NUMBER]($RUN_URL) of \`e2e.yml\` on \`main\`, attempt $RUN_ATTEMPT,"

if [ "$CONCLUSION" = success ]; then
    [ -n "$issue" ] || exit 0
    # Runs overlap, so a newer one may have ended red before this one. A newer run that is tried
    # again counts as red until it ends, as its end comes here too.
    newer=$(gh api "repos/$GH_REPO/actions/workflows/e2e.yml/runs?branch=main&per_page=100" \
        --jq "[.workflow_runs[] | select(.run_number > $RUN_NUMBER and
            (.event == \"push\" or .event == \"schedule\") and .conclusion != \"success\" and
            (.status == \"completed\" or .run_attempt > 1)) | .run_number][0] // empty")
    if [ -n "$newer" ]; then
        echo "issue $issue stays open, as run $newer is newer and not green"
        exit 0
    fi
    gh issue close "$issue" --comment "$run passed."
    exit 0
fi

# A job that was cancelled before it started has no step.
# shellcheck disable=SC2016 # the backquotes are Markdown's, and the $ is jq's
jobs=$(gh api "repos/$GH_REPO/actions/runs/$RUN_ID/attempts/$RUN_ATTEMPT/jobs?per_page=100" --jq '
    .jobs[] | select(.conclusion | IN("success", "skipped") | not) |
    ([.steps[] | select(.conclusion | IN("failure", "cancelled", "timed_out")) | "`\(.name)`"] |
        join(", ")) as $steps |
    "- `\(.name)`, \(.conclusion)" + if $steps == "" then "" else ": " + $steps end')
text="$run ended in \`$CONCLUSION\`."
[ -z "$jobs" ] || text+=$'\n\n'$jobs

if [ -n "$issue" ]; then
    gh issue comment "$issue" --body "$text"
    exit 0
fi
gh label create e2e --force --color b60205 \
    --description "main's e2e.yml is red: e2e-issue.yml opens and closes the issue"
gh issue create --label e2e --title "ci: main's e2e run is red" --body "$text

Each later red run adds a comment, and the next green one closes this issue."
