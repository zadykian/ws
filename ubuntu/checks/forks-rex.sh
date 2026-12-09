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

# session makes a forked session of the guest's Rex, as the app's key does, and prints its label.
session() { rex_in "$1" "do" ws_forked_claude --json | tr -d '"'; }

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

# press_none succeeds where a press of ws_reenter_forks enters no pane.
press_none() {
    local out
    out=$(rex_in "$1" "do" ws_reenter_forks --json 2>&1)
    [ "$out" = '""' ] || {
        echo "a second press entered: $out"
        return 1
    }
}

# rex_says succeeds where the output of rex CMD in the guest holds each word.
rex_says() {
    local out g=$1 cmd=$2 w
    shift 2
    out=$(rex_in "$g" "$cmd" 2>&1)
    for w in "$@"; do
        grep -qF -- "$w" <<<"$out" || {
            echo "rex $cmd lacks $w"
            return 1
        }
    done
}

# claude_runs succeeds where the fork runs a claude.
claude_runs() { incus exec "$1" -- pgrep -f '[c]laude' >/dev/null; }

# ended succeeds where the fork runs no claude.
ended() { ! claude_runs "$1"; }

# claude_ended succeeds where the fork's claude ends on SIGTERM, within the grace of 20 seconds.
claude_ended() {
    incus exec "$1" -- pkill -TERM -f '[c]laude' || return
    waits "$grace" ended "$1" || {
        echo "a claude runs in $1 still"
        return 1
    }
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

# recorded_in succeeds where the fork's record of a conversation names the fork.
recorded_in() {
    local out
    out=$(records "$1") && grep -qF "\"fork\":\"$1\"" <<<"$out"
}
