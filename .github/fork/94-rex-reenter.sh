#!/bin/bash
# The fork case of ws's re-entry action. A forked session's Rex server stops, and the restart brings
# its pane back as a shell. rex do types the line again: the stand-in claude resumes in the same
# fork, a second press changes nothing, and a fork that is gone is made again. A trap kills the
# session and drops the fork, the stand-in and its transcripts.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

tmp=$(mktemp -d)
label=
fork=
id=
gone() {
    if [ -n "$label" ]; then
        rex_ci kill "$label" >/dev/null 2>&1 || true
        drop "$label"
    fi
    drop_stand_in
    call incus exec ci -- rm -rf /root/.claude/projects/p94 || true
    rm -rf "$tmp"
}
trap gone EXIT

# recording_stand_in puts a claude of no login in ci, which a fork clones. It opens a transcript and
# runs the SessionStart hook's command as claude does. Then it logs its host, directory,
# REX_AUTOSTART, arguments and id to /root/stand-in.log, so the log shows the record. It waits up to
# 10 minutes for /root/stand-in.stop.
recording_stand_in() {
    call incus exec ci -- sh -c 'cat >/usr/local/bin/claude && chmod 755 /usr/local/bin/claude' <<'SH'
#!/bin/sh
id=
[ "$1" = --resume ] && id=$2
[ -n "$id" ] || id=$(cat /proc/sys/kernel/random/uuid)
mkdir -p /root/.claude/projects/p94
: >>"/root/.claude/projects/p94/$id.jsonl"
printf '{"session_id":"%s","cwd":"%s","source":"startup"}' "$id" "$(pwd -P)" |
    /usr/local/bin/ws ubuntu guest claude record
printf 'host=%s pwd=%s auto=%s args=%s id=%s\n' "$(hostname)" "$(pwd -P)" "${REX_AUTOSTART-unset}" "$*" "$id" >>/root/stand-in.log
for _ in $(seq 300); do
    [ -e /root/stand-in.stop ] && exit 0
    sleep 2
done
SH
}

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
launched() { label=$(rex_ci "do" ws_forked_claude --json | tr -d '"'); }
# forked sets fork to the name of the fork that holds the label, not name: must's local name
# would hide a global one.
forked() { fork=$(labelled "$label") && [ -n "$fork" ]; }
# log prints the stand-in's log in the fork $1.
log() { guest_fork exec "$1" -- cat /root/stand-in.log; }
logged() { log "$fork" >"$tmp/log" 2>/dev/null && [ -s "$tmp/log" ]; }
# restored holds where the session is listed again, its pane labelled fork:LABEL.
restored() {
    rex_ci ls --json | grep -qF "\"$label\"" &&
        rex_ci block ls -s "$label" --json | grep -qF "\"fork:$label\""
}
# pressed holds where the action entered the label's pane alone.
pressed() { [ "$(rex_ci "do" ws_reenter_forks --json)" = "\"$label\"" ]; }
# lines prints how many lines the stand-in's log holds in the fork $1.
lines() { log "$1" | wc -l; }
counted() { count=$(lines "$fork"); }
resumed() { log "$fork" | grep -qx "host=$fork pwd=/root auto=0 args=--resume $id id=$id"; }
# unlabelled holds where the pane has dropped its fork label, as the line's tail renames it.
unlabelled() {
    rex_ci block ls -s "$label" --json >"$tmp/blocks" &&
        ! grep -qF "fork:$label" "$tmp/blocks" && grep -qF '"shell"' "$tmp/blocks"
}
# removed fails where the list fails, which would show no fork too.
removed() {
    guest_fork list >"$tmp/list" 2>/dev/null &&
        ! awk -v label="$label" '$3 == label { found = 1 } END { exit !found }' "$tmp/list"
}

must "ci holds a stand-in claude" recording_stand_in
must "rex do starts a forked session" launched
must "the action prints a label of s and twelve digits" grep -Eqx 's[0-9]{12}' <<<"$label"
must "a fork of ci takes the label" waits 900 forked
must "the stand-in runs in the fork" waits 900 logged
must "it runs plain, in root's home, with REX_AUTOSTART=0" \
    grep -Eqx "host=$fork pwd=/root auto=0 args= id=[0-9a-f-]+" "$tmp/log"
id=$(sed -n 's/.* id=//p' "$tmp/log")

must "Rex's server stops" rex_ci server stop
must "the session and its labelled pane come back" waits 240 restored
must "the fork is still listed" waits 240 forked
must "the press enters the pane" waits 240 pressed
must "the stand-in runs again in the same fork with the resume's arguments" waits 240 resumed
must "the stand-in's log is read" counted
must "a second press prints no label" test "$(rex_ci "do" ws_reenter_forks --json)" = '""'
sleep 10
must "it starts nothing" test "$(lines "$fork")" = "$count"

old=$fork
must "Rex's server stops again" rex_ci server stop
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
must "a press prints no label" test "$(rex_ci "do" ws_reenter_forks --json)" = '""'
must "the host's plan exits 0" host_plan
