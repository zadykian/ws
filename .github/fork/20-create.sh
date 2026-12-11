#!/bin/bash
# The fork cases of create. ci makes a labelled fork by fork run, which runs true there. The host
# then checks what the copy made: the fork's keys, devices, directory, volumes and profile, and in
# the fork its name, machine-id, signing and empty Docker. A trap removes the fork.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

trap 'drop c1' EXIT
# of_ci holds where the fork $1 is ci-N, ci's, and holds the label c1.
of_ci() {
    [[ $1 =~ ^ci-[0-9]+$ ]] && [ "$(incus config get "$1" user.ws.parent)" = ci ] &&
        [ "$(incus config get "$1" user.ws.label)" = c1 ]
}

must "a labelled fork of ci runs true" boot incus exec ci -- /usr/local/bin/fork --label c1 -- true
name=$(labelled c1)
id=$(incus config get "$name" user.ws.uid)
must "the fork is ci-N, ci's, and holds the label" of_ci "$name"
must "the fork's id is above ci's" test "$id" -gt 900001
must "the label again runs true" boot incus exec ci -- /usr/local/bin/fork --label c1 -- true
must "the label again makes no fork" ci_lists 1
must "the fork's device fork connects to its own directory as its id" \
    device_is "$name" fork connect "unix:/run/ws/guests/$name/fork.sock" security.uid "$id"
must "the fork's device ssh-agent connects to ci's directory as ci's id" \
    device_is "$name" ssh-agent connect unix:/run/ws/guests/ci/ssh-agent.sock security.uid 900001
must "the fork's directory admits its id alone" test "$(stat -c '%a %u %g' "/run/ws/guests/$name")" = "710 0 $id"
must "the fork's root keeps ci's quota and reserves none" test \
    "$(zfs get -Hp -o value refquota,refreservation "ws/containers/$name" | paste -sd ' ')" = '25769803776 0'
must "the fork's Docker volume is ci's size and reserves none" test \
    "$(zfs get -Hp -o value refquota,refreservation "ws/custom/default_$name-docker" | paste -sd ' ')" = '8589934592 0'
must "the fork takes the profile ws-fork alone" test "$(incus list "^$name\$" --format csv --columns P)" = ws-fork
must "the fork's boot.autostart is unset" empty incus config get --expanded "$name" boot.autostart
must "the fork's hostname is its name" test "$(incus exec "$name" -- hostname)" = "$name"
must "the fork's machine-id is not ci's" test "$(incus exec "$name" -- cat /etc/machine-id)" != "$(incus exec ci -- cat /etc/machine-id)"
# shellcheck disable=SC2016 # the fork's shell expands the temporary directory
must "a commit in the fork is signed by ci's agent" incus exec "$name" -- bash -c 'cd "$(mktemp -d)" && git init -q &&
    git commit -q -S --allow-empty -m signed && git cat-file commit HEAD | grep -q ^gpgsig'
must "the fork's Docker holds no image" empty incus exec "$name" -- docker image ls -q
must "ci's Docker holds one" test -n "$(incus exec ci -- docker image ls -q)"
