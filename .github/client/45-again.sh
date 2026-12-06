#!/bin/bash
# A second mise bootstrap calls sudo not once, and its plan exits 0. The check of ws macos cable,
# as its unit runs it, prints nothing and exits 0.

set -eo pipefail
# shellcheck source=.github/client-mise.sh
. .github/client-mise.sh

fail=0
client_mark
client_bootstrap || {
    echo '::error::the second mise bootstrap failed'
    exit 1
}
calls=$(client_calls)
if [ "$calls" != 0 ]; then
    echo "::error::the second mise bootstrap called sudo $calls times, not once"
    fail=1
fi
client_bootstrap plan --detailed-exitcode || {
    echo "::error::the plan exited $?, not 0"
    fail=1
}
if ! out=$(ws macos cable --check 2>&1) || [ -n "$out" ]; then
    echo "::error::ws macos cable --check is not in sync:"
    printf '%s\n' "$out"
    fail=1
fi
exit "$fail"
