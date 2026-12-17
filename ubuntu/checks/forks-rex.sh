# shellcheck shell=bash disable=SC2154 # the script that sources it sets ws and state.
# What the checks of a forked Rex session share (ubuntu/checks/forks.md): forks-life.sh sources it,
# after forks-lib.sh. It drives the guest's Rex, and reads a fork's claude and its record.

grace=${GRACE:-20}

# rex_in runs rex as root in the guest, as the unit that serves Rex's socket does.
rex_in() {
    local g=$1
    shift
    incus exec "$g" -- env -i HOME=/root PATH="$path" XDG_RUNTIME_DIR=/run/user/0 rex "$@"
}

# reentered succeeds where the guest's Rex enters the pane of each label by ws_reenter_forks.
reentered() {
    local out g=$1 l
    shift
    out=$(rex_in "$g" "do" ws_reenter_forks --json 2>&1)
    for l in "$@"; do
        grep -qF -- "$l" <<<"$out" || {
            echo "rex entered: $out"
            return 1
        }
    done
}

# kept succeeds where the fork still runs one grace after its claude ended. The guard keeps a fork
# that holds work, and the pane's line removes one that does not.
kept() {
    sleep "$grace"
    listed_as "$1" "$2" running || {
        echo "the fork is gone: it held no work, so commit in the pane's repository first"
        return 1
    }
}

# records prints the fork's records of claude's conversations, a line each.
records() { incus exec "$1" -- find /var/lib/ws/claude-sessions -name '*.json' -exec cat {} +; }

# resumed succeeds where the fork runs a claude with --resume and the id of the fork's own record.
resumed() {
    local out id
    out=$(records "$1") || return
    id=$(sed -n "s/.*\"fork\":\"$1\".*\"id\":\"\([^\"]*\)\".*/\1/p" <<<"$out" | head -n 1)
    [ -n "$id" ] && incus exec "$1" -- pgrep -f "[c]laude.* --resume $id" >/dev/null
}
