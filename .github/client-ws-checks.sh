#!/bin/sh
# The client job's checks of ws macos tunnel loaded and of ws macos resolver. They replaced the
# functions of a script that another repository sourced. The job runs it from the repository's
# root, with ws's path in TUNNEL, once mise bootstrap has loaded the daemon
# (.github/workflows/ci.yml). A domain that ws macos resolver adds must show in scutil --dns.

set -eu
if [ -z "${TUNNEL-}" ]; then
    echo "::error::TUNNEL, ws's path, is unset: the client job sets it"
    exit 1
fi
fail=0

# error MESSAGE... prints an ::error:: line, and fails the script at its end.
error() {
    echo "::error::$*"
    fail=1
}

# must COMMAND... runs a subcommand in a subshell, so that a failure is an ::error:: too.
must() {
    ("$@") || error "$* failed, as above"
}

# until_ok SECONDS COMMAND... polls COMMAND every second.
until_ok() {
    n=$1
    shift
    while ! "$@" >/dev/null 2>&1; do
        n=$((n - 1))
        [ "$n" -gt 0 ] || return 1
        sleep 1
    done
}

"$TUNNEL" macos tunnel loaded || error 'ws macos tunnel loaded fails with the daemon loaded'

# shellcheck disable=SC2329 # called through until_ok
shown() {
    scutil --dns | awk '/^resolver #/ { d = 0 } /domain *: example\.test$/ { d = 1 }
        d && /nameserver\[0\] *: 198\.51\.100\.53$/ { found = 1 } END { exit !found }'
}
must "$TUNNEL" macos resolver example.test 198.51.100.53
until_ok 20 shown || error 'scutil --dns shows no resolver for example.test'
scutil --dns | grep -B 1 -A 3 'example.test' || true
must "$TUNNEL" macos resolver example.test
until_ok 20 eval '! shown' || error 'scutil --dns still shows example.test'
exit "$fail"
