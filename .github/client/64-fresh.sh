#!/bin/bash
# Fresh's copy must be mise's, root's and 0755, and the wrapper the role's. Fresh reads a malformed
# config with its defaults and exits 0, so the case reads what Fresh loaded through the wrapper.

set -eo pipefail

fail=0
# error MESSAGE... prints an ::error:: line, and fails the case at its end.
error() {
    echo "::error::$*"
    fail=1
}

shown=$(mktemp "${RUNNER_TEMP:-/tmp}/fresh.XXXXXXXX")
trap 'rm -f "$shown"' EXIT

if from=$(cd / && mise -C /opt/ws/macos which fresh); then
    cmp -s /usr/local/bin/fresh-editor "$from" || error "/usr/local/bin/fresh-editor is not mise's $from"
else
    error "mise has no fresh for /opt/ws"
fi
cmp -s /usr/local/bin/fresh macos/roles/fresh/files/fresh ||
    error "/usr/local/bin/fresh is not macos/roles/fresh/files/fresh"
for path in /usr/local/bin/fresh-editor /usr/local/bin/fresh; do
    owner=$(stat -f '%Su:%Sg %Lp' "$path") || {
        error "$path cannot be read"
        continue
    }
    [ "$owner" = "root:wheel 755" ] || error "$path is $owner, not root:wheel 755"
done

if (cd / && /usr/local/bin/fresh --cmd config show) >"$shown"; then
    .github/fresh-config-check.sh ~/.config/fresh/config.json "$shown" ||
        error "Fresh did not load the config that ws wrote, ~/.config/fresh/config.json"
else
    error "fresh --cmd config show failed"
fi
exit "$fail"
