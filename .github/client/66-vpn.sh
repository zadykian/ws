#!/bin/bash
# The VPN's profile of macOS's own client: a fixture's profile must pass plutil -lint. With no
# profile, status, off and uninstall must change nothing and call no sudo, and install under the
# Mac's WS_VPN: false must refuse. CI has no VPN's secrets and no one to approve a profile, so no
# case installs or switches one.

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
# vpn VERB CODE WORDS: ws macos vpn VERB with no profile must exit CODE and print WORDS.
vpn() {
    local status=0 out
    out=$(cd / && PATH="$client_trace:$PATH" ws macos vpn "$1" </dev/null 2>&1) || status=$?
    printf '%s\n' "$out"
    if [ "$status" != "$2" ] || ! grep -qF "$3" <<<"$out"; then
        error "ws macos vpn $1 exited $status with no profile, where $2 and '$3' were due"
    fi
}
vpn status 5 'no VPN profile of ws stands'
vpn off 0 'off changes nothing'
vpn uninstall 0 'uninstall changes nothing'
# The Mac's own file turns the VPN off, so install refuses before the secrets' clone.
printf 'WS_VPN: false\n' | sudo tee /etc/ws/values.yml >/dev/null
vpn install 1 'sets WS_VPN: false'
sudo rm -f /etc/ws/values.yml
calls=$(client_calls)
[ "$calls" = 0 ] || error "ws macos vpn status, off and uninstall called sudo $calls times with no profile, where none was due"
exit "$fail"
