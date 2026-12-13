#!/bin/bash
# The fork cases of the semaphores: a holder in main keeps a fork of main waiting, and the holder's kill
# frees the slot for the fork.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

# sem_in runs ws's sem command in the instance $1.
sem_in() {
    local at=$1
    shift
    call incus exec "$at" -- /usr/local/bin/ws ubuntu guest sem "$@"
}
# sem_lists holds where a line of main's sem list matches the pattern $1.
sem_lists() {
    local out
    out=$(sem_in main list) && grep -qE -- "$1" <<<"$out"
}
# ended holds where the process $1 has ended.
ended() { ! kill -0 "$1" 2>/dev/null; }

cleanup() {
    [ -z "${holder:-}" ] || kill "$holder" 2>/dev/null || true
    [ -z "${waiter:-}" ] || kill "$waiter" 2>/dev/null || true
    call incus exec main -- pkill -KILL -f 'ws ubuntu guest sem run ci1' || true
    call incus exec main -- pkill -KILL -f '^sleep 300$' || true
    call incus exec main -- rm -f /root/sem-held /root/sem-x || true
    drop s1
}
trap cleanup EXIT

must "main lists ci1 with its count of 1 and no holder" sem_lists '^ci1 +1 +- +-$'
must "an unknown name exits 70" exits 70 sem_in main run nosuch -- touch /root/sem-x
must "its command does not run" call incus exec main -- test ! -e /root/sem-x

# s1 boots before the holder starts: a boot that outlasts the holder's sleep would free ci1 before
# the fork asks for it.
must "main makes its fork s1" boot incus exec main -- /usr/local/bin/fork --label s1 -- true
name=$(labelled s1)
must "main lists its fork s1" test -n "$name"

timeout 600 incus exec main -- /usr/local/bin/ws ubuntu guest sem run ci1 -- \
    sh -c 'touch /root/sem-held; exec sleep 300' >/dev/null 2>&1 &
holder=$!
must "a holder in main takes ci1 and runs its command within 30 s" waits 30 incus exec main -- test -e /root/sem-held

timeout 600 incus exec "$name" -- /usr/local/bin/ws ubuntu guest sem run ci1 -- touch /root/sem-got >/dev/null 2>&1 &
waiter=$!
must "main's list names main holding ci1 and the fork waiting within 30 s" waits 30 sem_lists \
    "^ci1 +1 +main \(since [0-9]+[smhd]\) +$name \(since [0-9]+[smhd]\)$"
must "the fork's command waits while main holds ci1" call incus exec "$name" -- test ! -e /root/sem-got

must "the holder is killed" call incus exec main -- pkill -KILL -f 'ws ubuntu guest sem run ci1'
must "the fork's command runs within 30 s of the kill" waits 30 incus exec "$name" -- test -e /root/sem-got
must "the fork's sem run ends within 30 s" waits 30 ended "$waiter"
must "the fork's sem run exits with its command's code" wait "$waiter"
waiter=
must "ci1 has no holder left within 10 s" waits 10 sem_lists '^ci1 +1 +- +-$'
