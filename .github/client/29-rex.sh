#!/bin/bash
# mise bootstrap (28-bootstrap.sh) installed Rex's app and the font as mise's casks, by the role
# rex. The runner holds neither before it (10-runner.sh). It also wrote ws's Lua module,
# /etc/ws/rex.lua, and put the line that loads it at the top of ~/.config/rex/init.lua. The app's
# hosts and settings are the runbook's steps, so no other file of the app's is read here.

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

cmp -s /etc/ws/rex.lua macos/roles/rex/files/ws.lua || error '/etc/ws/rex.lua is not macos/roles/rex/files/ws.lua'
[ "$(stat -f %Su:%Lp /etc/ws/rex.lua)" = root:644 ] || error "/etc/ws/rex.lua is not root's at 644"
[ "$(head -n 1 ~/.config/rex/init.lua)" = 'dofile("/etc/ws/rex.lua")' ] ||
    error "$HOME/.config/rex/init.lua does not start with the line that loads the module"
# The cask's command line reads the file and starts no server. Where the cask links none, the check
# is left out, and a warning says so.
rex=/opt/homebrew/bin/rex
if [ -x "$rex" ]; then
    out=$("$rex" config check ~/.config/rex/init.lua 2>&1) || error "rex config check refuses init.lua: $out"
else
    echo "::warning::the cask links no $rex, so rex config check did not read init.lua"
fi
exit "$fail"
