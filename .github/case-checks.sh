# shellcheck shell=bash
# The host job's two kinds of case, which host-checks.sh and guest-checks.sh source and never run
# (.github/workflows/host.md). A must fails the job, and a try warns alone.

# The trial alone: a failed must is an error line and the script goes on, so one run shows each.
fail() {
    echo "::error::$*"
    echo "$*" >>/tmp/ws-trial-failed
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
