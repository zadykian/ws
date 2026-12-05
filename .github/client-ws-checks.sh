#!/bin/sh
# The client job's check of ws macos tunnel loaded. It replaced a function of a script that another
# repository sourced. The job runs it from the repository's root, with ws's path in TUNNEL, once
# mise bootstrap has loaded the daemon (.github/workflows/ci.yml).

set -eu
if [ -z "${TUNNEL-}" ]; then
    echo "::error::TUNNEL, ws's path, is unset: the client job sets it"
    exit 1
fi

"$TUNNEL" macos tunnel loaded || {
    echo "::error::ws macos tunnel loaded fails with the daemon loaded"
    exit 1
}
