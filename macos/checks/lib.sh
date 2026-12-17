# shellcheck shell=bash
# What the Mac's checks share: macos/checks/README.md. A script sources it and runs a check a
# function. A check prints ok or FAIL, and changes nothing on the Mac.

fails=0
# tree is ws's tree on the Mac, which holds the roles' files that the checks read.
tree=${WS_TREE:-/opt/ws}
# mise pours the formulae into Homebrew's prefix, where the checks find them.
brew=${WS_BREW:-/opt/homebrew}
PATH=$brew/bin:$PATH

pass() { printf 'ok   %s\n' "$1"; }
fail() {
    printf 'FAIL %s: %s\n' "$1" "$2"
    fails=$((fails + 1))
}
info() { printf 'info %s\n' "$*"; }

# check runs the command and prints ok where it succeeds, else FAIL with the last line it printed.
check() {
    local name=$1 out
    shift
    if out=$("$@" 2>&1); then pass "$name"; else fail "$name" "$(printf '%s' "$out" | tail -n 1)"; fi
}

keyboard=$tree/macos/roles/keyboard/mise.macos.toml

# hotkey_entries prints keyboard's hotkeys, a line each. "ID on CODE KEY MODIFIERS" is one that it
# turns on at a key, and "ID off" one whose enabled it sets false.
hotkey_entries() {
    awk '
        function entry(   p) {
            if (domain != "\"com.apple.symbolichotkeys\"") return
            if (n == 2 && ids[2] == "enabled" && value == "false") print ids[1], "off"
            if (n == 1 && index(value, "enabled = true") && index(value, "parameters = [")) {
                p = substr(value, index(value, "parameters = [") + 14)
                p = substr(p, 1, index(p, "]") - 1)
                gsub(/,/, "", p)
                print ids[1], "on", p
            }
        }
        /^[ \t]*\[/ { entry(); domain = value = ""; n = 0 }
        /^domain *=/ { domain = $3 }
        /^path *=/ {
            p = substr($0, index($0, "[") + 1)
            p = substr(p, 1, index(p, "]") - 1)
            gsub(/[" ]/, "", p)
            n = split(p, ids, ",")
        }
        /^value *=/ { value = substr($0, index($0, "=") + 1); sub(/^ */, "", value) }
        END { entry() }
    ' "$keyboard"
}

# off_ids prints the ID of each hotkey that keyboard turns off.
off_ids() { hotkey_entries | awk '$2 == "off" { print $1 }'; }

finish() { [ "$fails" -eq 0 ]; }
