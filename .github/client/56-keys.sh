#!/bin/bash
# The keys that mise bootstrap's units of ssh and git set up. The cases that this file sources use
# its functions, and end with the job's files.

set -eo pipefail
# shellcheck source=.github/client-mise.sh
. .github/client-mise.sh

tmpdir=${TMPDIR:-/tmp}
tmp=$(mktemp -d "${tmpdir%/}/client-keys.XXXXXXXX")
# restores lists the functions that put back what a sourced file's cases changed, run at the exit.
restores=
# shellcheck disable=SC2329 # the trap below calls it
keys_restore() {
    for each in $restores; do
        "$each" || true
    done
    rm -rf "$tmp"
}
trap keys_restore EXIT
trap 'exit 1' HUP INT TERM
fail=0
nl=$'\n'

# error MESSAGE... prints an ::error:: line, and fails the case at its end.
error() {
    echo "::error::$*"
    fail=1
}

# boots runs mise bootstrap, which must pass, and its plan, which must then change nothing. out
# holds what the bootstrap printed.
boots() {
    out=$(client_bootstrap 2>&1) || {
        error "mise bootstrap failed: $out"
        return 0
    }
    client_bootstrap plan --detailed-exitcode >/dev/null 2>&1 || error "the plan after mise bootstrap exited $?, not 0"
}

# shellcheck source=.github/client-identity-checks.sh
. .github/client-identity-checks.sh
# shellcheck source=.github/client-git-checks.sh
. .github/client-git-checks.sh
exit "$fail"
