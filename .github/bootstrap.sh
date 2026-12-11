#!/bin/sh
# CI's run of ws ubuntu host setup, as on a new machine. It runs on the tree in /opt/ws in place, as
# the checkout is not a tag for setup to fetch. Usage: bootstrap.sh [ARG]..., ARG setup's flags.
set -eu
if [ ! -x /usr/local/bin/ws ]; then
    echo '::error::/usr/local/bin/ws is missing: .tools/install-build installs it.'
    exit 1
fi
exec /usr/local/bin/ws ubuntu host setup "$@"
