#!/bin/bash
# The fork cases of claude's session command, over a stand-in claude that needs no login or network.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

tmp=$(mktemp -d)
project=/root/.claude/projects/-root-p92
gone() {
    drop c92
    drop_stand_in
    call incus exec main -- rm -rf /root/p92 "$project" || true
    rm -rf "$tmp"
}
trap gone EXIT

# session runs claude's session command in /root/p92 of main or, with $1 = fork, of its fork c92. It
# keeps the stand-in's line in $tmp/out and the command's stderr in $tmp/err.
session() {
    local -a at=(/usr/local/bin/ws ubuntu guest claude session)
    [ "$1" = fork ] && at=(/usr/local/bin/fork --label c92 -- "${at[@]}")
    boot incus exec main --cwd /root/p92 -- "${at[@]}" >"$tmp/out" 2>"$tmp/err"
}
# line holds where the stand-in's line has the field $1 with the value $2.
line() { grep -qx -- "host=.* pwd=/root/p92 auto=$1 args=$2 id=.*" "$tmp/out"; }
# the_id prints the id of the stand-in's last line.
the_id() { sed -n 's/.* id=//p' "$tmp/out"; }
# record prints the fork c92's records.
record() { guest_fork exec "$(labelled c92)" -- sh -c 'cat /var/lib/ws/claude-sessions/*.json'; }

must "main's settings hold the record hook" call incus exec main -- grep -q 'guest claude record' /root/.claude/settings.json
must "main's settings keep Rex's hook" call incus exec main -- grep -q 'rex __internal session-start' /root/.claude/settings.json
must "main holds a stand-in claude" stand_in -r -root-p92
must "main holds a directory" call incus exec main -- mkdir -p /root/p92

must "the first session in the fork exits 0" session fork
must "it runs plain claude with REX_AUTOSTART=0" line 0 ""
id=$(the_id)
must "its transcript is in the volume main shares" call incus exec main -- test -f "$project/$id.jsonl"
must "the fork's record holds the id" grep -q "\"id\":\"$id\"" <(record)
must "the fork's record holds the directory" grep -q '"dir":"/root/p92"' <(record)
must "the fork's record names the fork" grep -q "\"fork\":\"$(labelled c92)\"" <(record)
must "main holds no record" call incus exec main -- test ! -e /var/lib/ws/claude-sessions

must "the second session exits 0" session fork
must "it resumes the record's id" line 0 "--resume $id"
must "the record keeps the id" grep -q "\"id\":\"$id\"" <(record)

must "main loses the transcript" call incus exec main -- rm -f "$project/$id.jsonl"
must "the third session exits 0" session fork
must "it runs plain claude again" line 0 ""
must "it says on stderr that the transcript is gone" grep -q 'is gone' "$tmp/err"
new=$(the_id)
must "the new conversation has a new id" test "$new" != "$id"
must "the record follows the new id" grep -q "\"id\":\"$new\"" <(record)

must "a session in main exits 0" session main
must "it runs plain claude with REX_AUTOSTART unset" line unset ""
must "main still holds no record" call incus exec main -- test ! -e /var/lib/ws/claude-sessions
