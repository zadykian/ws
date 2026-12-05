#!/bin/bash
# The toolkit's plugins on the Mac (macos/roles/claude/README.md#stateclaude-plugins). The job drops
# the apps, so no cask brings claude: the unit must have nothing to do. The case then installs claude
# by its own installer, and links it where the cask would. After a setup, claude must list the
# toolkit's marketplace and its plugins on at user scope. The check must be quiet, and the plan
# exit 0. claude stays, so the later runs find the plugins in place.

set -eo pipefail
# shellcheck source=.github/client-mise.sh
. .github/client-mise.sh

bin=/opt/homebrew/bin/claude
quiet() {
    local out
    if ! out=$(ws macos claude plugins --check 2>&1) || [ -n "$out" ]; then
        echo "::error::ws macos claude plugins --check is not quiet $1:"
        printf '%s\n' "$out"
        return 1
    fi
}

if [ -e "$bin" ]; then
    echo "::error::$bin is on the runner before the case, as no cask of the apps runs here"
    exit 1
fi
quiet 'with no claude'
script=$(curl -fsSL --retry 3 https://claude.ai/install.sh)
printf '%s\n' "$script" | bash
ln -s "$HOME/.local/bin/claude" "$bin"
client_bootstrap || {
    echo '::error::ws macos setup with claude in place failed'
    exit 1
}
fail=0
bash .github/claude-toolkit-checks.sh "$bin" || {
    echo "::error::claude lacks the toolkit's marketplace, or one of its plugins on at user scope"
    fail=1
}
# The plan below runs the unit's check too, but lets it print: this asks for no output.
quiet 'after a setup' || fail=1
client_bootstrap plan --detailed-exitcode || {
    echo "::error::the plan after the toolkit's setup exited $?, not 0"
    fail=1
}
exit "$fail"
