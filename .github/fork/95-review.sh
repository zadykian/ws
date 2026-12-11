#!/bin/bash
# The fork cases of the review rounds' commands, in ci, which is no fork and takes no WS_REVIEW. The
# host job makes no reviewer guest, and holds no claude token, so no round runs here.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

# review_ci runs the round's command in ci with no token on its standard input, and keeps its
# standard error in $tmp/err.
review_ci() { call incus exec ci -- /usr/local/bin/ws ubuntu guest review run "$@" </dev/null 2>"$tmp/err"; }
# round_ci asks the service for a round from ci, and keeps its standard error in $tmp/err.
round_ci() { call incus exec ci -- /usr/local/bin/ws ubuntu guest review round "$@" </dev/null 2>"$tmp/err"; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

must "a pull request that does not read exits 64" exits 64 review_ci acme/ws
must "a call outside a fork exits 64" exits 64 review_ci acme/ws#1
must "it says the call is no fork's" grep -qF "review: this is no fork" "$tmp/err"
must "it binds no pull request in ci" call incus exec ci -- test ! -e /var/lib/ws/review/pr

must "a round's call of a pull request that does not read exits 64" exits 64 round_ci acme/ws
must "a round's call on a host with no reviewer guest exits 69" exits 69 round_ci acme/ws#1
must "it says no guest takes WS_REVIEW" grep -qF "no guest takes WS_REVIEW" "$tmp/err"
