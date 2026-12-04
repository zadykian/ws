#!/bin/bash
# The runner. It must hold none of what setup installs or writes, so that each case reads setup's
# work. That is Ghostty, Zed, Rex, their font and cld, their files, and seward's keys.

set -eo pipefail

sw_vers
uname -m
ssh -V
ls -ld / /usr /usr/local /usr/local/bin 2>&1 || true

fail=0
for path in /Applications/Ghostty.app ~/Applications/Ghostty.app /Applications/Zed.app \
    ~/Applications/Zed.app ~/.config/zed ~/.local/bin/cld ~/.config/ghostty \
    /Applications/Rex.app ~/Applications/Rex.app \
    "$HOME/Library/Application Support/com.mitchellh.ghostty" ~/Library/Fonts/"${FONT:?}" \
    /Library/Fonts/"$FONT" ~/.ssh/ws-auth ~/.ssh/ws-sign; do
    if [ -e "$path" ]; then
        echo "::error::the runner has $path already"
        fail=1
    fi
done
exit "$fail"
