#!/bin/bash
# The toolkit's case on either side, run as the user of the claude it names. claude lists the
# toolkit's marketplace from its repository, at any ref, and each plugin on at user scope
# (internal/claudecfg/README.md#the-toolkit). Run as `claude-toolkit-checks.sh CLAUDE`.
set -euo pipefail

claude=$1
list=$(cd "$(dirname "$0")/../internal/claudecfg/files" && pwd)/toolkit.json
# claude reads a project's settings where it runs, so it runs in the home, as the units do.
cd "$HOME"
"$claude" plugin marketplace list --json | jq -e --slurpfile t "$list" \
    'any(.[]; .name == $t[0].marketplace.name and .repo == $t[0].marketplace.source)' >/dev/null
"$claude" plugin list --json | jq -e --slurpfile t "$list" \
    '[.[] | select(.scope == "user" and .enabled) | .id] as $on |
        all($t[0].plugins[]; . + "@" + $t[0].marketplace.name | IN($on[]))' >/dev/null
