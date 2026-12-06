#!/bin/bash
# The fork cases of claude's session command, over a stand-in claude that no login or network is
# needed for. The stand-in prints its directory, REX_AUTOSTART and arguments, opens a transcript and
# runs the SessionStart hook's command as claude does. A trap drops the fork c92 and what ci holds.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

tmp=$(mktemp -d)
project=/root/.claude/projects/-root-p92
gone() {
    drop c92
    call incus exec ci -- rm -rf /usr/local/bin/claude /root/p92 "$project" || true
    rm -rf "$tmp"
}
trap gone EXIT

stand_in() {
    call incus exec ci -- sh -c 'cat >/usr/local/bin/claude && chmod 755 /usr/local/bin/claude && mkdir -p /root/p92' <<'SH'
#!/bin/sh
id=
[ "$1" = --resume ] && id=$2
[ -n "$id" ] || id=$(cat /proc/sys/kernel/random/uuid)
printf 'pwd=%s auto=%s argv=%s id=%s\n' "$(pwd -P)" "${REX_AUTOSTART-unset}" "$*" "$id"
mkdir -p /root/.claude/projects/-root-p92
: >>"/root/.claude/projects/-root-p92/$id.jsonl"
printf '{"session_id":"%s","cwd":"%s","source":"startup"}' "$id" "$(pwd -P)" |
    /usr/local/bin/ws ubuntu guest claude record
SH
}
# session runs claude's session command in /root/p92 of ci or, with $1 = fork, of its fork c92. It
# keeps the stand-in's line in $tmp/out and the command's stderr in $tmp/err.
session() {
    local -a at=(/usr/local/bin/ws ubuntu guest claude session)
    [ "$1" = fork ] && at=(/usr/local/bin/fork --name c92 -- "${at[@]}")
    boot incus exec ci --cwd /root/p92 -- "${at[@]}" >"$tmp/out" 2>"$tmp/err"
}
# line holds where the stand-in's line has the field $1 with the value $2.
line() { grep -qx -- "pwd=/root/p92 auto=$1 argv=$2 id=.*" "$tmp/out"; }
# the_id prints the id of the stand-in's last line.
the_id() { sed -n 's/.* id=//p' "$tmp/out"; }
# record prints the fork c92's records.
record() { guest_fork exec "$(labelled c92)" -- sh -c 'cat /var/lib/ws/claude-sessions/*.json'; }

must "ci's settings hold the record hook" call incus exec ci -- grep -q 'guest claude record' /root/.claude/settings.json
must "ci's settings keep Rex's hook" call incus exec ci -- grep -q 'rex __internal session-start' /root/.claude/settings.json
must "ci holds a stand-in claude and a directory" stand_in

must "the first session in the fork exits 0" session fork
must "it runs plain claude with REX_AUTOSTART=0" line 0 ""
id=$(the_id)
must "its transcript is in the volume ci shares" call incus exec ci -- test -f "$project/$id.jsonl"
must "the fork's record holds the id" grep -q "\"id\":\"$id\"" <(record)
must "the fork's record holds the directory" grep -q '"dir":"/root/p92"' <(record)
must "the fork's record names the fork" grep -q "\"fork\":\"$(labelled c92)\"" <(record)
must "ci holds no record" call incus exec ci -- test ! -e /var/lib/ws/claude-sessions

must "the second session exits 0" session fork
must "it resumes the record's id" line 0 "--resume $id"
must "the record keeps the id" grep -q "\"id\":\"$id\"" <(record)

must "ci loses the transcript" call incus exec ci -- rm -f "$project/$id.jsonl"
must "the third session exits 0" session fork
must "it runs plain claude again" line 0 ""
must "it says on stderr that the transcript is gone" grep -q 'is gone' "$tmp/err"
new=$(the_id)
must "the new conversation has a new id" test "$new" != "$id"
must "the record follows the new id" grep -q "\"id\":\"$new\"" <(record)

must "a session in ci exits 0" session ci
must "it runs plain claude with REX_AUTOSTART unset" line unset ""
must "ci still holds no record" call incus exec ci -- test ! -e /var/lib/ws/claude-sessions
