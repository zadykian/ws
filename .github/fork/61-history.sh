#!/bin/bash
# The fork cases of the history volume. A command typed in a fork's bash reaches main's database.
# Two forks write into it at once and leave it whole, and the volume outlives the forks.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

db=/var/lib/ws/history/history.db
trap 'drop y1 y2 y3' EXIT

# kept holds where the pool lists the custom volume $1.
kept() {
    local out
    out=$(incus storage volume list ws type=custom --format csv --columns n) && grep -qx -- "$1" <<<"$out"
}
# in_fork runs a command in the fork $1 through main, with the env that ws's bashrc gives atuin. It
# adds a session of the fork's name, which atuin's commands need outside a shell's hooks.
in_fork() {
    boot incus exec -T main -- /usr/local/bin/ws ubuntu guest fork exec "$1" -- env -i HOME=/root \
        PATH=/usr/local/bin:/usr/bin:/bin ATUIN_SESSION="$1" ATUIN_CONFIG_DIR=/etc/ws/atuin \
        ATUIN_DB_PATH="$db" "${@:2}"
}
# typed types a command and exit into an interactive bash of the fork $1 under a pty, as ble.sh
# loads on no pipe. bash reads root's ~/.bashrc, so ws's bashrc and atuin's hooks.
typed() {
    printf 'echo ws-ci-history-1\nexit\n' |
        boot incus exec -T main -- /usr/local/bin/ws ubuntu guest fork exec "$1" -- env -i HOME=/root \
            USER=root LANG=C.UTF-8 TERM=xterm PATH=/usr/local/bin:/usr/bin:/bin \
            script -qec 'bash -i' /dev/null >/dev/null
}
# found holds where main's atuin finds the typed command. atuin's history start writes the row as
# the command starts, so no retry waits for it.
found() {
    local out
    out=$(call incus exec main -- env -i HOME=/root ATUIN_SESSION=ws-ci ATUIN_CONFIG_DIR=/etc/ws/atuin \
        ATUIN_DB_PATH="$db" /usr/local/bin/atuin search --cmd-only ws-ci-history-1) &&
        grep -qxF 'echo ws-ci-history-1' <<<"$out"
}
# writes makes 100 entries in the fork $1, each by atuin's start and end, as a shell's hooks do.
writes() {
    # shellcheck disable=SC2016 # the fork's bash expands the loop
    in_fork "$1" bash -c 'for i in $(seq 100); do
        id=$(atuin history start -- "echo ws-ci-race-$ATUIN_SESSION-$i") && atuin history end --exit 0 "$id" || exit 1
    done'
}
# at_once runs writes in the forks $1 and $2 at the same time, and holds where both pass.
at_once() {
    local first second
    writes "$1" &
    first=$!
    writes "$2" &
    second=$!
    wait "$first" && wait "$second"
}
# whole holds where main's database counts the 200 entries of the two forks and passes SQLite's
# integrity check.
whole() {
    local out
    # shellcheck disable=SC2016 # python's code, not the shell's
    out=$(call incus exec main -- python3 -I -c 'import sqlite3, sys
db = sqlite3.connect(sys.argv[1])
print(db.execute("select count(*) from history where command like ?", ("echo ws-ci-race-%",)).fetchone()[0])
print(db.execute("pragma integrity_check").fetchone()[0])' "$db") && [ "$out" = "$(printf '200\nok')" ]
}

must "main's device history is its volume at /var/lib/ws/history" \
    device_is main history source main-history path /var/lib/ws/history
must "the volume is shifted" test "$(incus storage volume get ws main-history security.shifted)" = true
must "a fork of main is made" boot incus exec main -- /usr/local/bin/fork --label y1 -- true
one=$(labelled y1)
must "the fork's device history is main's volume" device_is "$one" history source main-history
must "a command typed in the fork's bash runs" typed "$one"
must "main's atuin finds the fork's command" found
must "a second fork of main is made" boot incus exec main -- /usr/local/bin/fork --label y2 -- true
must "a third fork of main is made" boot incus exec main -- /usr/local/bin/fork --label y3 -- true
must "two forks write 100 entries each at once" at_once "$(labelled y2)" "$(labelled y3)"
must "main reads all 200 entries from a whole database" whole
drop y1 y2 y3
must "the volume stays" kept main-history
must "main's atuin still finds the fork's command" found
