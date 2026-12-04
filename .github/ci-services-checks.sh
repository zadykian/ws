#!/bin/bash
# The host job's cases of what the host serves ci (.github/workflows/host.md). They run as root on
# the host once ci runs. They cover the apt cache and the fork service. host-checks.sh runs this
# last.
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

must "the host's apt cache serves ci" "$(dirname "$0")/apt-cache-checks.sh"
must "the fork service serves ci" "$(dirname "$0")/fork/checks.sh"
