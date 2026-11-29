#!/bin/bash
# Tries case-checks.sh's must and try on commands that pass and fail. A must that fails stops its
# script with an ::error:: line. A try that fails prints a ::warning:: line, and its script goes
# on. Each prints ok where its command passes. CI's lint job runs it.
set -euo pipefail

cases=$(cd "$(dirname "$0")" && pwd)/case-checks.sh
failed=0

# run SCRIPT runs SCRIPT in a shell of the host job's options, with the cases sourced, and prints
# its output, then its exit code.
run() {
    local rc=0 out
    out=$(bash -c "set -euo pipefail; . '$cases'; $1" 2>&1) || rc=$?
    printf '%s\nexit %s\n' "$out" "$rc"
}

# expect NAME SCRIPT WANT fails the test where SCRIPT's output and exit code are not WANT.
expect() {
    local got
    got=$(run "$2")
    if [ "$got" != "$3" ]; then
        printf 'case-checks-test: %s\nwant:\n%s\ngot:\n%s\n' "$1" "$3" "$got" >&2
        failed=1
    fi
}

expect "a must that passes says ok" \
    'must "a case" true; echo after' $'ok: a case\nafter\nexit 0'
expect "a must that fails stops the script" \
    'must "a case" false; echo after' $'::error::a case\nexit 1'
expect "a try that passes says ok" \
    'try "a case" true; echo after' $'ok: a case\nafter\nexit 0'
expect "a try that fails warns, and the script goes on" \
    'try "a case" false; echo after' $'::warning::a case\nafter\nexit 0'
expect "a try passes its arguments whole" \
    'try "a case" test "a b" = "a b"' $'ok: a case\nexit 0'

exit "$failed"
