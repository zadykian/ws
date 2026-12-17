#!/bin/bash
# With a second server's file beside ws's, ws macos values print --server ws must pass.

set -eo pipefail
# shellcheck source=.github/client-conf.sh
. .github/client-conf.sh

conf=/etc/ws
second=$conf/servers/lab
trap 'sudo rm -rf "$second"' EXIT

# Lab's file, as a second server's: conf_server names it.
conf_server=lab
{
    echo 'WS_SLOT: 1'
} | conf_write "$conf"
conf_server=ws

ws macos values print --server ws >"$RUNNER_TEMP/server.out" 2>&1 || {
    cat "$RUNNER_TEMP/server.out"
    echo '::error::ws macos values print --server ws failed with a second server beside it'
    exit 1
}
