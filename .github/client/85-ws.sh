#!/bin/bash
# The tree's build of ws in /usr/local/bin.

set -eo pipefail

ws=/usr/local/bin/ws
out=$("$ws")
echo "$out"
grep -q '^Usage:' <<<"$out"
status=0
"$ws" nonesuch || status=$?
[ "$status" = 2 ]
