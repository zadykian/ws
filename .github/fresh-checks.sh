#!/bin/bash
# The host job's cases of ws's Fresh, run as root after setup on the host and in main. Both take
# the same wrapper and config template (ubuntu/roles/fresh/README.md).
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

# Fresh loads a malformed config with its defaults and exits 0, so this reads what it loaded.
fresh_config() {
    local shown
    shown=$(mktemp)
    fresh --cmd config show >"$shown" &&
        "$(dirname "$0")/fresh-config-check.sh" /root/.config/fresh/config.json "$shown"
}
must "Fresh loads the config that ws wrote" fresh_config
# A login shell reads /etc/profile.d/ws-editor.sh, which names ws's Fresh the editor.
# shellcheck disable=SC2016 # the login shell expands the variables, not this one
must "a login shell's editor is ws's Fresh" env -u EDITOR -u VISUAL bash -lc \
    'test "$EDITOR" = fresh && test "$VISUAL" = fresh && test "$(command -v fresh)" = /usr/local/bin/fresh'
