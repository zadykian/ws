#!/bin/bash
# The fork cases of the semaphores, whose WS_SEMAPHORES holds ci1, a slot of 1. A holder in ci keeps
# a fork of ci waiting, and the holder's kill frees the slot for the fork. A trap kills what the
# case started and removes the fork.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

# sem_in runs ws's sem command in the instance $1.
sem_in() {
    local at=$1
    shift
    call incus exec "$at" -- /usr/local/bin/ws ubuntu guest sem "$@"
}
# within runs a command once a second until it passes, for at most $1 seconds.
within() {
    local n=$1
    shift
    for _ in $(seq "$n"); do
        "$@" && return 0
        sleep 1
    done
    return 1
}
# ci1_line prints ci1's line of ci's sem list.
ci1_line() { sem_in ci list | grep -E '^ci1 '; }

cleanup() {
    [ -z "${holder:-}" ] || kill "$holder" 2>/dev/null || true
    [ -z "${waiter:-}" ] || kill "$waiter" 2>/dev/null || true
    call incus exec ci -- pkill -KILL -f 'ws ubuntu guest sem run ci1' || true
    call incus exec ci -- pkill -KILL -f '^sleep 300$' || true
    call incus exec ci -- rm -f /root/sem-held /root/sem-x || true
    drop s1
}
trap cleanup EXIT

must "ci lists ci1 with its count of 1 and no holder" bash -c "$(declare -f ci1_line sem_in call)
    ci1_line | grep -qE '^ci1 +1 +- +-$'"
must "an unknown name exits 70, and its command does not run" bash -c "$(declare -f sem_in call)
    rc=0; sem_in ci run nosuch -- touch /root/sem-x || rc=\$?
    [ \$rc = 70 ] && call incus exec ci -- test ! -e /root/sem-x"

# s1 boots before the holder starts: a boot that outlasts the holder's sleep would free ci1 before
# the fork asks for it.
must "ci makes its fork s1" bash -c "$(declare -f boot)
    boot incus exec ci -- /usr/local/bin/fork --name s1 -- true >/dev/null"
name=$(labelled s1)
must "ci lists its fork s1" test -n "$name"

timeout 600 incus exec ci -- /usr/local/bin/ws ubuntu guest sem run ci1 -- \
    sh -c 'touch /root/sem-held; exec sleep 300' >/dev/null 2>&1 &
holder=$!
must "a holder in ci takes ci1 and runs its command within 30 s" within 30 incus exec ci -- test -e /root/sem-held

timeout 600 incus exec "$name" -- /usr/local/bin/ws ubuntu guest sem run ci1 -- touch /root/sem-got >/dev/null 2>&1 &
waiter=$!
must "ci's list names ci holding ci1 and the fork waiting within 30 s" within 30 bash -c "$(declare -f ci1_line sem_in call)
    ci1_line | grep -qE '^ci1 +1 +ci \(since [0-9]+[smhd]\) +$name \(since [0-9]+[smhd]\)$'"
must "the fork's command waits while ci holds ci1" call incus exec "$name" -- test ! -e /root/sem-got

must "the holder is killed" call incus exec ci -- pkill -KILL -f 'ws ubuntu guest sem run ci1'
must "the fork's command runs within 30 s of the kill" within 30 incus exec "$name" -- test -e /root/sem-got
must "the fork's sem run ends within 30 s" within 30 bash -c "! kill -0 $waiter 2>/dev/null"
must "the fork's sem run exits with its command's code" wait "$waiter"
waiter=
must "ci1 has no holder left within 10 s" within 10 bash -c "$(declare -f ci1_line sem_in call)
    ci1_line | grep -qE '^ci1 +1 +- +-$'"
