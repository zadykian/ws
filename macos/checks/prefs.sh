#!/bin/bash
# The real Mac's checks of its preferences: trials 2, 3 and 4. Run as the Mac's user, as
# `prefs.sh [CHECK...]`, a trial's number each or none for all three. It changes nothing. The
# page is macos/checks/README.md.
set -uo pipefail

dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=macos/checks/lib.sh
. "$dir/lib.sh"

# pref DOMAIN KEY TYPE VALUE succeeds where defaults read-type prints TYPE and the value is VALUE.
pref() {
    local type value
    type=$(defaults read-type "$1" "$2" 2>/dev/null | sed 's/^Type is //') || type=
    value=$(defaults read "$1" "$2" 2>/dev/null) || value=
    [ "$type" = "$3" ] || {
        echo "$1 $2 is of type '$type', not $3"
        return 1
    }
    awk -v a="$value" -v b="$4" -v t="$3" \
        'BEGIN { exit !((t == "float" || t == "integer") ? a + 0 == b + 0 : a == b) }' || {
        echo "$1 $2 is $value, not $4"
        return 1
    }
}

# types is each preference that desktop and keyboard write: DOMAIN|KEY|TYPE|VALUE, the type as
# defaults read-type prints it. A bool reads as 1 or 0.
types() {
    cat <<'EOT'
com.apple.dock|tilesize|integer|74
com.apple.dock|show-recents|boolean|0
com.apple.dock|minimize-to-application|boolean|1
com.apple.dock|wvous-br-corner|integer|1
com.apple.finder|FXPreferredViewStyle|string|clmv
com.apple.finder|NewWindowTarget|string|PfHm
com.apple.finder|ShowRecentTags|boolean|0
com.apple.assistant.support|Assistant Enabled|boolean|0
com.apple.screencapture|target|string|clipboard
com.apple.screencapture|target-screenshot|string|clipboard
com.apple.screencapture|target-screenrecording|string|file
com.apple.screencapture|style|string|selection
com.apple.WindowManager|EnableStandardClickToShowDesktop|boolean|0
com.apple.WindowManager|EnableTiledWindowMargins|boolean|0
com.apple.WindowManager|EnableTilingByEdgeDrag|boolean|0
com.apple.WindowManager|EnableTopTilingByEdgeDrag|boolean|0
com.apple.WindowManager|EnableTilingOptionAccelerator|boolean|0
com.apple.WindowManager|StandardHideWidgets|boolean|1
com.apple.WindowManager|StageManagerHideWidgets|boolean|1
NSGlobalDomain|AppleInterfaceStyle|string|Dark
NSGlobalDomain|AppleInterfaceStyleSwitchesAutomatically|boolean|0
NSGlobalDomain|AppleShowAllExtensions|boolean|1
NSGlobalDomain|AppleShowScrollBars|string|Always
NSGlobalDomain|AppleEnableSwipeNavigateWithScrolls|boolean|0
NSGlobalDomain|NSGlassTintAmount|float|1
NSGlobalDomain|com.apple.trackpad.scaling|float|0.5
NSGlobalDomain|com.apple.sound.beep.volume|float|0
NSGlobalDomain|com.apple.sound.beep.sound|string|/System/Library/Sounds/Tink.aiff
NSGlobalDomain|com.apple.sound.uiaudio.enabled|integer|0
NSGlobalDomain|TSMLanguageIndicatorEnabled|string|0
EOT
}

# in_doubt lists the preferences whose domain or type the review doubted.
in_doubt() {
    printf '%s\n' \
        'NSGlobalDomain com.apple.sound.uiaudio.enabled' \
        'com.apple.screencapture target-screenshot' \
        'com.apple.screencapture target-screenrecording' \
        'NSGlobalDomain NSGlassTintAmount'
}

check2() {
    local domain key type value
    while IFS='|' read -r domain key type value; do
        check "2 $domain $key is $type" pref "$domain" "$key" "$type" "$value"
    done < <(types)
    while read -r domain key; do
        info "$domain $key: $(defaults read-type "$domain" "$key" 2>&1), $(defaults read "$domain" "$key" 2>&1)"
    done < <(in_doubt)
}

# layout_src is the role's copy of the layout, and bundle is where the Mac keeps it.
layout_src=$tree/macos/roles/keyboard/files/ws.bundle
bundle=${WS_LAYOUT:-/Library/Keyboard Layouts/ws.bundle}

# layout_alone succeeds where the bundle holds the role's files and no other.
layout_alone() {
    [ "$(cd "$bundle" && find . -type f | sort)" = "$(cd "$layout_src" && find . -type f | sort)" ] || {
        echo "the bundle's files differ from the role's"
        return 1
    }
}

check3() {
    check "3 the bundle holds the role's files alone" layout_alone
}

# hotkey ID PATH WANT succeeds where the value at AppleSymbolicHotKeys.ID.PATH reads WANT.
hotkey() {
    local got
    got=$(plutil -extract "AppleSymbolicHotKeys.$1.$2" raw -o - - <<<"$hotkeys" 2>/dev/null) || got=
    [ "$got" = "$3" ] || {
        echo "hotkey $1 $2 is '$got', not $3"
        return 1
    }
}

# hotkey_on ID CODE KEY MODIFIERS succeeds where hotkey ID is on at that key.
hotkey_on() {
    hotkey "$1" enabled true && hotkey "$1" value.type standard &&
        hotkey "$1" value.parameters.0 "$2" && hotkey "$1" value.parameters.1 "$3" &&
        hotkey "$1" value.parameters.2 "$4"
}

check4() {
    local id state code key mods lacked=''
    hotkeys=$(defaults export com.apple.symbolichotkeys - 2>&1)
    while read -r id state code key mods; do
        [ "$state" = on ] || continue
        check "4 hotkey $id is on at keyboard's keys $code $key $mods" hotkey_on "$id" "$code" "$key" "$mods"
    done < <(hotkey_entries)
    for id in $(off_ids); do
        check "4 hotkey $id is off" hotkey "$id" enabled false
        plutil -extract "AppleSymbolicHotKeys.$id.value" raw -o - - <<<"$hotkeys" >/dev/null 2>&1 || lacked="$lacked $id"
    done
    info "off IDs that macOS lacked, which mise made:${lacked:- none}"
    info "34 and 98 stay as macOS has them: $(plutil -extract AppleSymbolicHotKeys.34.enabled raw -o - - <<<"$hotkeys" 2>&1), $(plutil -extract AppleSymbolicHotKeys.98.enabled raw -o - - <<<"$hotkeys" 2>&1)"
}

main() {
    local arg all=(2 3 4)
    [ $# -gt 0 ] || set -- "${all[@]}"
    for arg in "$@"; do
        case $arg in
        2) check2 ;;
        3) check3 ;;
        4) check4 ;;
        *)
            echo "prefs.sh: no check $arg here" >&2
            exit 2
            ;;
        esac
    done
    finish
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
