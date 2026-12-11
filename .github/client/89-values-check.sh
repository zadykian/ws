#!/bin/bash
# The frame's check of the values. A WS_REMOTE_SSH_PORT in the LAN host's file needs a WS_REMOTE.
# The plan of mise bootstrap must fail and name the key and its file, as ws macos values check does.
# The key goes with the case, even on a failure, and the plan must pass again.

set -eo pipefail
# shellcheck source=.github/client-conf.sh
. .github/client-conf.sh
# shellcheck source=.github/client-mise.sh
. .github/client-mise.sh

conf=/etc/ws
trap 'conf_set "$conf" WS_REMOTE_SSH_PORT' EXIT

conf_set "$conf" 'WS_REMOTE_SSH_PORT: 22022'
status=0
out=$(client_bootstrap plan 2>&1) || status=$?
if [ "$status" = 0 ] || ! printf '%s\n' "$out" | grep -qF 'servers/ws/values.yml: WS_REMOTE_SSH_PORT needs WS_REMOTE'; then
    echo "::error::mise bootstrap's plan exited $status, printing '$out', where a failure and the pair's refusal were due"
    exit 1
fi

conf_set "$conf" WS_REMOTE_SSH_PORT
out=$(client_bootstrap plan 2>&1) || {
    echo "::error::the plan with the key dropped failed: $out"
    exit 1
}
