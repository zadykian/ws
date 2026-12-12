#!/bin/bash
# The fork cases of the review rounds' commands, in main, which is no fork and takes no WS_REVIEW.
# The host job's reviewer guest is review, by default, but the host holds no claude token before the
# secrets' cases, so no round runs here.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

# review_main runs the round's command in main with no token on its standard input, and keeps its
# standard error in $tmp/err.
review_main() { call incus exec main -- /usr/local/bin/ws ubuntu guest review run "$@" </dev/null 2>"$tmp/err"; }
# round_main asks the service for a round from main, and keeps its standard error in $tmp/err.
round_main() { call incus exec main -- /usr/local/bin/ws ubuntu guest review round "$@" </dev/null 2>"$tmp/err"; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

must "a pull request that does not read exits 64" exits 64 review_main acme/ws
must "a call outside a fork exits 64" exits 64 review_main acme/ws#1
must "it says the call is no fork's" grep -qF "review: this is no fork" "$tmp/err"
must "it binds no pull request in main" call incus exec main -- test ! -e /var/lib/ws/review/pr

must "a round's call of a pull request that does not read exits 64" exits 64 round_main acme/ws
must "a round's call on a host with no claude token exits 69" exits 69 round_main acme/ws#1
must "it says the host holds no claude token" grep -qF "the host holds no claude token for reviews" "$tmp/err"
