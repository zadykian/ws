# shellcheck shell=bash
# The host job's two kinds of case, which host-checks.sh and guest-checks.sh source and never run
# (.github/workflows/host.md). A must fails the job, and a try warns alone.

fail() {
    echo "::error::$*"
    exit 1
}

# must NAME COMMAND... stops the script where COMMAND fails.
must() {
    local name=$1
    shift
    "$@" || fail "$name"
    echo "ok: $name"
}

# try NAME COMMAND... warns where COMMAND fails, and the script goes on. Only a case that waits on a
# service outside the runner is one, as the job's page lists.
try() {
    local name=$1
    shift
    if "$@"; then
        echo "ok: $name"
    else
        echo "::warning::$name"
    fi
}
