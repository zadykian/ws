#!/bin/bash
# Tries e2e-issue.sh against a stand-in gh, which answers each read from a file and logs each write.
set -euo pipefail

script=$(cd "$(dirname "$0")" && pwd)/e2e-issue.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
failed=0

# A read takes gh's own arguments, `api URL --jq FILTER`, and an unknown call fails. BREAK fails the
# call whose arguments open with it.
mkdir "$tmp/bin"
cat >"$tmp/bin/gh" <<'EOF'
#!/bin/bash
set -euo pipefail
if [ -n "${BREAK:-}" ] && [[ $* == "$BREAK"* ]]; then
    echo 'HTTP 502' >&2
    exit 1
fi
case "$1 $2" in
'api repos/o/ws/issues?labels=e2e&state=open&per_page=100') file=issues ;;
'api repos/o/ws/actions/workflows/e2e.yml/runs?branch=main&per_page=100') file=runs ;;
'api repos/o/ws/actions/runs/900/attempts/2/jobs?per_page=100') file=jobs ;;
'label create' | 'issue create' | 'issue comment' | 'issue close')
    printf '%s\n' "$*" >>"$STAND_IN/writes"
    exit 0
    ;;
*)
    echo "no such call: $*" >&2
    exit 1
    ;;
esac
[ "$3" = --jq ] && [ "$#" = 4 ]
jq -r "$4" "$STAND_IN/$file"
EOF
chmod +x "$tmp/bin/gh"
export STAND_IN=$tmp PATH="$tmp/bin:$PATH"
export GH_REPO=o/ws RUN_ID=900 RUN_NUMBER=50 RUN_ATTEMPT=2 RUN_URL=https://example.com/runs/900

none='[]'
open='[{"number": 7, "user": {"login": "github-actions[bot]"}}]'
by_hand='[{"number": 8, "user": {"login": "someone"}}]'
failure='{"jobs": [
    {"name": "later", "conclusion": "skipped", "steps": []},
    {"name": "install", "conclusion": "success", "steps": [{"name": "Cases", "conclusion": "success"}]},
    {"name": "host", "conclusion": "failure", "steps": [
        {"name": "Build ws", "conclusion": "success"}, {"name": "The cases", "conclusion": "failure"},
        {"name": "The secrets key", "conclusion": "skipped"}]},
    {"name": "client", "conclusion": "cancelled", "steps": [
        {"name": "Set up", "conclusion": "cancelled"}, {"name": "Doctor", "conclusion": "cancelled"}]}]}'
cancelled='{"jobs": [{"name": "host", "conclusion": "cancelled", "steps": []}]}'

# run_of NUMBER EVENT STATUS CONCLUSION ATTEMPT prints the list of main's runs, with that one beside
# this run. Its title is another's text, which no write may hold.
run_of() {
    jq -n --argjson n "$1" --arg e "$2" --arg s "$3" --arg c "$4" --argjson a "$5" '{workflow_runs: [
        {run_number: $n, event: $e, status: $s, conclusion: (if $c == "" then null else $c end),
            run_attempt: $a, display_title: "a title"},
        {run_number: 50, event: "push", status: "completed", conclusion: "success", run_attempt: 2}]}'
}
alone=$(run_of 49 push completed failure 1)

# try NAME WANT CONCLUSION ISSUES RUNS JOBS runs the script, which must exit 0 and write WANT alone.
try() {
    printf '%s\n' "$4" >"$tmp/issues"
    printf '%s\n' "$5" >"$tmp/runs"
    printf '%s\n' "$6" >"$tmp/jobs"
    : >"$tmp/writes"
    if ! CONCLUSION=$3 "$script" >"$tmp/out" 2>&1; then
        echo "FAIL $1: the script failed"
        cat "$tmp/out"
        failed=1
    elif ! diff <(printf '%s' "${2:+$2$'\n'}") "$tmp/writes"; then
        echo "FAIL $1: the writes differ (<: wanted)"
        failed=1
    fi
}

# shellcheck disable=SC2016 # the backquotes are Markdown's
run='Run [50](https://example.com/runs/900) of `e2e.yml` on `main`, attempt 2,'
# opened TEXT prints the writes that open an issue of TEXT.
opened() {
    cat <<EOF
label create e2e --force --color b60205 --description main's e2e.yml is red: e2e-issue.yml opens and closes the issue
issue create --label e2e --title ci: main's e2e run is red --body $1

Each later red run adds a comment, and the next green one closes this issue.
EOF
}
# shellcheck disable=SC2016 # the backquotes are Markdown's
red=$run' ended in `failure`.

- `host`, failure: `The cases`
- `client`, cancelled: `Set up`, `Doctor`'
# shellcheck disable=SC2016 # the backquotes are Markdown's
stopped=$run' ended in `cancelled`.

- `host`, cancelled'
# shellcheck disable=SC2016 # the backquotes are Markdown's
unstarted=$run' ended in `startup_failure`.'
closed="issue close 7 --comment $run passed."

try 'a first red run' "$(opened "$red")" failure "$none" "$alone" "$failure"
try 'a second red run' "issue comment 7 --body $red" failure "$open" "$alone" "$failure"
try 'a cancelled run' "$(opened "$stopped")" cancelled "$none" "$alone" "$cancelled"
try 'a run with no job' "$(opened "$unstarted")" startup_failure "$none" "$alone" '{"jobs": []}'
try 'a red run beside an issue by hand' "$(opened "$red")" failure "$by_hand" "$alone" "$failure"

try 'a green run, the issue open' "$closed" success "$open" "$alone" "$none"
try 'a green run, no issue' '' success "$none" "$alone" "$none"
try 'a green run beside an issue by hand' '' success "$by_hand" "$alone" "$none"
try 'a green run, a newer red one' '' success "$open" "$(run_of 51 push completed failure 1)" "$none"
try 'a green run, a newer cancelled night' '' success "$open" \
    "$(run_of 51 schedule completed cancelled 1)" "$none"
try 'a green run, a newer one tried again' '' success "$open" \
    "$(run_of 51 push in_progress '' 2)" "$none"
try 'a green run, a newer one not ended' "$closed" success "$open" \
    "$(run_of 51 push in_progress '' 1)" "$none"
try 'a green run, a newer green one' "$closed" success "$open" \
    "$(run_of 51 push completed success 1)" "$none"
try 'a green run, a newer red one by hand' "$closed" success "$open" \
    "$(run_of 51 workflow_dispatch completed failure 1)" "$none"

# breaks CALL CONCLUSION ISSUES: the script must fail where gh fails CALL.
breaks() {
    printf '%s\n' "$3" >"$tmp/issues"
    printf '%s\n' "$alone" >"$tmp/runs"
    printf '%s\n' "$failure" >"$tmp/jobs"
    if BREAK=$1 CONCLUSION=$2 "$script" >"$tmp/out" 2>&1; then
        echo "FAIL a failed call: $1 did not fail the script"
        failed=1
    elif ! grep -qx 'HTTP 502' "$tmp/out"; then
        echo "FAIL a failed call: the script never called $1"
        failed=1
    fi
}
breaks 'api repos/o/ws/issues' success "$open"
breaks 'api repos/o/ws/actions/workflows' success "$open"
breaks 'issue close' success "$open"
breaks 'api repos/o/ws/actions/runs' failure "$none"
breaks 'issue comment' failure "$open"
breaks 'label create' failure "$none"
breaks 'issue create' failure "$none"

if [ "$failed" = 0 ]; then echo "e2e-issue-test: ok"; fi
exit "$failed"
