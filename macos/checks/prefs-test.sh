# shellcheck shell=bash
# The cases of prefs.sh's functions. checks-test.sh sources the file, with its temp dir, its
# stand-ins and expect, so that each file stays under the size cap.
# shellcheck disable=SC2016 # each stand-in's body expands its variables when it runs, not here
# shellcheck disable=SC2154 # tmp and dir are checks-test.sh's, which sources the file

# The preferences' types come from defaults read-type, as the real tool prints them.
cat >"$tmp/bin/defaults" <<'DEF'
#!/bin/sh
case "$1" in
read-type) echo "Type is $(grep -F "|$3|" "$TYPES" | head -n 1 | cut -d'|' -f3)" ;;
read) grep -F "|$3|" "$TYPES" | head -n 1 | cut -d'|' -f4 ;;
esac
DEF
chmod +x "$tmp/bin/defaults"
inside prefs.sh types >"$tmp/types"
TYPES=$tmp/types expect "preferences of the types the roles write" ok nofail prefs.sh check2
sed 's/|tilesize|integer|/|tilesize|float|/' "$tmp/types" >"$tmp/types-float"
TYPES=$tmp/types-float expect "preferences with one of another type" fail nofail prefs.sh check2
TYPES=$tmp/types-float expect "a tilesize of another type" fail inside prefs.sh pref com.apple.dock tilesize integer 74
TYPES=$tmp/types expect "a mismatched value" fail inside prefs.sh pref com.apple.dock tilesize integer 75

# Each key of the table, but the Dock's and Finder's, is named in a role's file.
for key in $(inside prefs.sh types | awk -F'|' '$1 != "com.apple.dock" && $1 != "com.apple.finder" && $2 !~ / / { print $2 }'); do
    expect "$key is written by a role" ok grep -qF "$key" "$dir/../roles/desktop/mise.macos.toml" "$dir/../roles/keyboard/mise.macos.toml"
done

# plutil -extract prints one value of the hotkeys' plist, and fails where there is none.
stub plutil 'grep -m1 "^$2=" "$PLUTIL_DB" | cut -d= -f2- | grep .'
{
    echo AppleSymbolicHotKeys.61.enabled=true
    echo AppleSymbolicHotKeys.61.value.type=standard
    echo AppleSymbolicHotKeys.61.value.parameters.0=32
    echo AppleSymbolicHotKeys.61.value.parameters.1=49
    echo AppleSymbolicHotKeys.61.value.parameters.2=1048576
    echo AppleSymbolicHotKeys.7.enabled=false
} >"$tmp/plist"
on61() { hotkeys=x hotkey_on 61 32 49 1048576; }
on61_wrong() { hotkeys=x hotkey_on 61 32 49 524288; }
off7() { hotkeys=x hotkey 7 enabled false; }
off61() { hotkeys=x hotkey 61 enabled false; }
PLUTIL_DB=$tmp/plist expect "hotkey 61 on at Command+Space" ok inside prefs.sh on61
PLUTIL_DB=$tmp/plist expect "hotkey 61 on at another modifier" fail inside prefs.sh on61_wrong
PLUTIL_DB=$tmp/plist expect "hotkey 7 off" ok inside prefs.sh off7
PLUTIL_DB=$tmp/plist expect "hotkey 61 not off" fail inside prefs.sh off61
expect "the 63 off hotkeys are read" ok test "$(inside prefs.sh off_ids | wc -l)" -eq 63

# check4 reads each hotkey and its keys from keyboard's file. The plist holds them as mise writes.
on_read() { inside prefs.sh hotkey_entries | awk '$2 == "on" && NF == 5 && $3 $4 $5 ~ /^[0-9]+$/' | wc -l; }
expect "the three on hotkeys are read with their keys" ok test "$(on_read)" -eq 3
inside prefs.sh hotkey_entries | while read -r id state code key mods; do
    k=AppleSymbolicHotKeys.$id
    if [ "$state" = on ]; then
        printf '%s\n' "$k.enabled=true" "$k.value.type=standard" "$k.value.parameters.0=$code" \
            "$k.value.parameters.1=$key" "$k.value.parameters.2=$mods"
    else
        printf '%s\n' "$k.enabled=false" "$k.value=x"
    fi
done >"$tmp/hotkeys"
sed 's/^\(AppleSymbolicHotKeys\.64\.value\.parameters\.2=\).*/\10/' "$tmp/hotkeys" >"$tmp/hotkeys-64"
PLUTIL_DB=$tmp/hotkeys expect "the hotkeys as keyboard writes them" ok nofail prefs.sh check4
PLUTIL_DB=$tmp/hotkeys-64 expect "hotkey 64 at other keys" fail nofail prefs.sh check4

# The layout's bundle holds the role's files alone.
cp -R "$dir/../roles/keyboard/files/ws.bundle" "$tmp/layout"
export WS_LAYOUT=$tmp/layout
expect "a bundle of the role's files alone" ok inside prefs.sh layout_alone
printf x >"$tmp/layout/Contents/extra"
expect "a bundle with a file more" fail inside prefs.sh layout_alone
rm "$tmp/layout/Contents/extra" "$tmp/layout/Contents/version.plist"
expect "a bundle with a file less" fail inside prefs.sh layout_alone
