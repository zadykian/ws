#!/bin/bash
# values.yml's cable keys. Their checks run ws macos cable.

set -eo pipefail
# shellcheck source=.github/client-mise.sh
. .github/client-mise.sh

sh .github/client-setup-checks.sh
