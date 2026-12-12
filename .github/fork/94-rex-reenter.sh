#!/bin/bash
# The fork case of ws's re-entry action, once a forked session's Rex server stops and its restart
# brings the pane back as a shell.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

tmp=$(mktemp -d)
label=
fork=
id=
gone() {
    if [ -n "$label" ]; then
        rex_main kill "$label" >/dev/null 2>&1 || true
        drop "$label"
    fi
    drop_stand_in
    call incus exec main -- rm -rf /root/.claude/projects/p94 || true
    rm -rf "$tmp"
}
trap gone EXIT

# waits polls every 2 seconds. The fork's start and its log each wait as long as boot does.
WAITS_STEP=2
# restored holds where the session is listed again, its pane labelled fork:LABEL.
restored() {
    rex_main ls --json | grep -qF "\"$label\"" &&
        rex_main block ls -s "$label" --json | grep -qF "\"fork:$label\""
}
# pressed holds where the action entered the label's pane alone.
pressed() { [ "$(rex_main "do" ws_reenter_forks --json)" = "\"$label\"" ]; }
# lines prints how many lines the stand-in's log holds in the fork $1.
lines() { log "$1" | wc -l; }
counted() { count=$(lines "$fork"); }
resumed() { log "$fork" | grep -qx "host=$fork pwd=/root auto=0 args=--resume $id id=$id"; }

must "main holds a stand-in claude" stand_in -r p94 -w
must "rex do starts a forked session" launched
must "the action prints a label of s and twelve digits" grep -Eqx 's[0-9]{12}' <<<"$label"
must "a fork of main takes the label" waits 900 forked
must "the stand-in runs in the fork" waits 900 logged
must "it runs plain, in root's home, with REX_AUTOSTART=0" \
    grep -Eqx "host=$fork pwd=/root auto=0 args= id=[0-9a-f-]+" "$tmp/log"
id=$(sed -n 's/.* id=//p' "$tmp/log")

must "Rex's server stops" rex_main server stop
must "the session and its labelled pane come back" waits 240 restored
must "the fork is still listed" waits 240 forked
must "the press enters the pane" waits 240 pressed
must "the stand-in runs again in the same fork with the resume's arguments" waits 240 resumed
must "the stand-in's log is read" counted
must "a second press prints no label" test "$(rex_main "do" ws_reenter_forks --json)" = '""'
sleep 10
must "it starts nothing" test "$(lines "$fork")" = "$count"

old=$fork
must "Rex's server stops again" rex_main server stop
must "the session and its pane come back again" waits 240 restored
must "the fork is removed by hand" guest_fork remove --force "$old"
must "the press enters the pane" waits 240 pressed
must "a new fork takes the label" waits 900 forked
must "it is not the old one" test "$fork" != "$old"
must "the stand-in runs in it" waits 900 logged
must "it runs plain, with no resume" grep -Eqx "host=$fork pwd=/root auto=0 args= id=[0-9a-f-]+" "$tmp/log"

must "the stand-in ends" guest_fork exec "$fork" -- touch /root/stand-in.stop
must "the fork goes as it ends" waits 240 removed
must "the pane drops its label" waits 240 unlabelled
must "a press prints no label" test "$(rex_main "do" ws_reenter_forks --json)" = '""'
must "the host's plan exits 0" host_plan
