#!/bin/bash
# The VPN's profile of macOS's own client: a fixture's profile must pass plutil -lint, and uninstall
# with no profile must change nothing and call no sudo. CI has no VPN's secrets and no one to
# approve a profile, so no case installs one.

set -eo pipefail
# shellcheck source=.github/client-mise.sh
. .github/client-mise.sh

fail=0
# error MESSAGE... prints an ::error:: line, and fails the case at its end.
error() {
    echo "::error::$*"
    fail=1
}

# The test builds the profile from a CA and a key that it makes, and runs plutil -lint on it. It
# skips where plutil is missing, so the case reads that it passed.
go=$(sh .tools/run -path go) || {
    echo '::error::cannot get the pinned Go'
    exit 1
}
out=$(GOPATH=$PWD/.cache/go GOMODCACHE=$PWD/.cache/go/pkg/mod GOCACHE=$PWD/.cache/go-build GOTOOLCHAIN=local \
    GOWORK=off CGO_ENABLED=0 "$go" test -v -run '^TestTheProfilePassesPlutil$' ./macos/roles/vpn 2>&1) ||
    error "the profile's test failed"
printf '%s\n' "$out"
grep -q -- '--- PASS: TestTheProfilePassesPlutil' <<<"$out" || error "plutil -lint did not pass the fixture's profile"

client_trace_sudo
client_mark
status=0
out=$(cd / && PATH="$client_trace:$PATH" ws macos vpn uninstall </dev/null 2>&1) || status=$?
printf '%s\n' "$out"
if [ "$status" != 0 ] || ! grep -qF 'uninstall changes nothing' <<<"$out"; then
    error "ws macos vpn uninstall exited $status with no profile, where 0 and no change were due"
fi
calls=$(client_calls)
[ "$calls" = 0 ] || error "ws macos vpn uninstall called sudo $calls times with no profile, not once"
exit "$fail"
