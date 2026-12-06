#!/bin/bash
# The fork case of ws's Rex action. rex do starts a session whose pane types the command that runs
# claude in a fork, over a stand-in claude. The fork goes as the stand-in ends. A trap kills the
# sessions and drops the fork and the stand-in.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

tmp=$(mktemp -d)
label=
fork=
block=
gone() {
    if [ -n "$label" ]; then
        rex_ci kill "$label" >/dev/null 2>&1 || true
        drop "$label"
    fi
    rex_ci kill ws-case-93 >/dev/null 2>&1 || true
    drop_stand_in
    rm -rf "$tmp"
}
trap gone EXIT

# waits SECONDS COMMAND... runs the command 2 seconds apart until it passes or the time is out. The
# fork's start and its log each wait as long as boot does, 900 seconds, and each other step 240.
waits() {
    local end=$((SECONDS + $1))
    shift
    while ! "$@"; do
        [ "$SECONDS" -lt "$end" ] || return 1
        sleep 2
    done
}
# in_tmp holds where the pane's shell has started in /tmp, as Rex's process method reads it.
in_tmp() { rex_ci block call -b "$block" process | grep -E '"cwd": ?"/tmp"' >/dev/null; }
listed() { rex_ci ls | awk -v label="$label" '$1 == label { found = 1 } END { exit !found }'; }
# forked sets fork to the name of the fork that holds the label, not name: must's local name
# would hide a global one.
forked() { fork=$(labelled "$label") && [ -n "$fork" ]; }
# started sets block to the session's first block, and launched sets label to the action's.
started() { block=$(rex_ci block ls -s ws-case-93 -q --short=false) && [ -n "$block" ]; }
launched() { label=$(rex_ci "do" ws_forked_claude -b "$block" --json | tr -d '"'); }
logged() { guest_fork exec "$fork" -- cat /root/stand-in.log >"$tmp/log" 2>/dev/null && [ -s "$tmp/log" ]; }
# removed fails where the list fails, which would show no fork too.
removed() {
    guest_fork list >"$tmp/list" 2>/dev/null &&
        ! awk -v label="$label" '$3 == label { found = 1 } END { exit !found }' "$tmp/list"
}
said() { rex_ci capture -s "$label" | grep -F "fork: removed $fork" >/dev/null; }
# unlabelled holds where the pane has dropped its fork label, as the line's tail renames it.
unlabelled() {
    rex_ci block ls -s "$label" --json >"$tmp/blocks" &&
        ! grep -qF "fork:$label" "$tmp/blocks" && grep -qF '"shell"' "$tmp/blocks"
}

must "ci holds a stand-in claude" stand_in
must "rex makes a session in /tmp" rex_ci new ws-case-93 --cwd /tmp
must "the session's block is listed" started
must "its shell has started in /tmp" waits 240 in_tmp

must "rex do runs the action" launched
must "the action prints a label of s and twelve digits" grep -Eqx 's[0-9]{12}' <<<"$label"
must "rex lists the session by it" listed
must "its pane is labelled fork:LABEL" grep -qF "\"fork:$label\"" <(rex_ci block ls -s "$label" --json)

must "a fork of ci takes the label" waits 900 forked
must "the stand-in runs in the fork" waits 900 logged
must "it runs in the fork, plain, in the pane's directory, with REX_AUTOSTART=0" \
    grep -qx "host=$fork pwd=/tmp auto=0 args=" "$tmp/log"

must "the stand-in ends" guest_fork exec "$fork" -- touch /root/stand-in.stop
must "the fork goes as it ends" waits 240 removed
must "the pane says the fork was removed" waits 240 said
must "the pane drops its label" waits 240 unlabelled
must "the host's plan exits 0" host_plan
