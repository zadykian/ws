#!/bin/bash
# The host job's cases of what the host serves main (.github/workflows/README.md#the-host-job), as
# root on the host once main runs. Usage: ci-services-checks.sh IMAGE, the image that host-checks.sh
# pulls.
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

must "main's Docker volume holds Docker's data and no snapshot" "$(dirname "$0")/docker-volume-checks.sh" "$1"
must "the host's apt cache serves main" "$(dirname "$0")/apt-cache-checks.sh"
must "the fork service serves main" "$(dirname "$0")/fork/checks.sh"
must "the host's mirrors serve main's second pull" "$(dirname "$0")/registry-checks.sh"
must "main pushes a build cache to the host's registry and reads it back" "$(dirname "$0")/registry-cache-checks.sh"
