#!/bin/bash
# mise bootstrap (28-bootstrap.sh) installed Ghostty and its font as mise's casks. It wrote
# /etc/ws/ghostty, root's, as ws.ghostty whole, and ended the config that Ghostty's menu opens with
# the line that reads it. The runner has no config of Ghostty's of its own (10-runner.sh), so that
# config is Ghostty's default. Ghostty must take the config, and find the font that it names.

set -eo pipefail
# shellcheck source=.github/client-mise.sh
. .github/client-mise.sh

config="$HOME/Library/Application Support/com.mitchellh.ghostty/config.ghostty"
wsghostty=macos/roles/ghostty/files/ws.ghostty
ghostty=/Applications/Ghostty.app/Contents/MacOS/ghostty
fail=0
error() {
    echo "::error::$*"
    fail=1
}

[ -d /Applications/Ghostty.app ] || error 'mise bootstrap installed no /Applications/Ghostty.app'
for cask in ghostty font-jetbrains-mono-nerd-font; do
    client_cask "$cask" || error "mise's packages status names no cask $cask that mise manages"
done
[ -f ~/Library/Fonts/"${FONT:?}" ] || error "mise bootstrap installed no $FONT"
cmp -s /etc/ws/ghostty "$wsghostty" || error "/etc/ws/ghostty is not $wsghostty"
owner=$(stat -f '%Su %Lp' /etc/ws/ghostty)
[ "$owner" = "root 644" ] || error "/etc/ws/ghostty is $owner, not root 644"
[ "$(tail -n 1 "$config")" = 'config-file = ?/etc/ws/ghostty' ] ||
    error "Ghostty's config does not end with the line that reads /etc/ws/ghostty"
[ "$(grep -cx 'config-file = ?/etc/ws/ghostty' "$config")" = 1 ] ||
    error "Ghostty's config does not read /etc/ws/ghostty once"
# `+validate-config` reads the config as the app does, /etc/ws/ghostty and its theme included, and
# names each line it refuses. It leaves the fonts alone, and a family that names no font falls
# back to Ghostty's own JetBrains Mono, which looks the same. So +list-fonts, which looks a
# family up as the config does, must find the last one of /etc/ws/ghostty.
"$ghostty" +validate-config || error 'Ghostty refuses its config, above'
family=$(sed -n 's/^font-family = \(..*\)$/\1/p' "$wsghostty" | tail -n 1)
# macOS's font server at times reads none of the cask's files as they land. It reads them at the
# directory's next change, as a Mac's does at its next login. So the case changes the directory's
# time, and gives the server 20 s.
touch ~/Library/Fonts
fonts=
for _ in 1 2 3 4 5 6 7 8 9 10; do
    fonts=$("$ghostty" +list-fonts --family="$family") ||
        error "ghostty +list-fonts --family='$family' failed"
    [ -z "$fonts" ] || break
    sleep 2
done
printf '%s\n' "$fonts"
[ -n "$fonts" ] || error "Ghostty finds no font of the family '$family'"
exit "$fail"
