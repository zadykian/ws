#!/bin/bash
# mise bootstrap (28-bootstrap.sh) installed Rex's app and the font as mise's casks, by the role
# rex. The runner holds neither before it (10-runner.sh). The app's hosts and settings are the
# runbook's steps, so no file of the app's is read here.

set -eo pipefail
# shellcheck source=.github/client-mise.sh
. .github/client-mise.sh

fail=0
error() {
    echo "::error::$*"
    fail=1
}

[ -d /Applications/Rex.app ] || error 'mise bootstrap installed no /Applications/Rex.app'
for cask in rex-app font-jetbrains-mono-nerd-font; do
    client_cask "$cask" || error "mise's packages status names no cask $cask that mise manages"
done
[ -f ~/Library/Fonts/"${FONT:?}" ] || error "mise bootstrap installed no $FONT"
exit "$fail"
