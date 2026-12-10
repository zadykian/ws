#!/bin/bash
# The host job's cases of what the host serves ci (.github/workflows/host.md). They run as root on
# the host once ci runs. They cover the apt cache, Docker's volume, the fork service and the
# registry mirrors. host-checks.sh runs this last, with the image that it pulls as the argument.
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

must "ci's Docker volume holds Docker's data and no snapshot" "$(dirname "$0")/docker-volume-checks.sh" "$1"
must "the host's apt cache serves ci" "$(dirname "$0")/apt-cache-checks.sh"
must "the fork service serves ci" "$(dirname "$0")/fork/checks.sh"
must "the host's mirrors serve ci's second pull" "$(dirname "$0")/registry-checks.sh"
must "ci pushes a build cache to the host's registry and reads it back" "$(dirname "$0")/registry-cache-checks.sh"
