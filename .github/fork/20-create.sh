#!/bin/bash
# The fork cases of create. ci makes a labelled fork by fork run, which runs true there. The host
# then checks what the copy made: the fork's keys, devices, directory, volumes and profile, and in
# the fork its name, machine-id, signing and empty Docker. A trap removes the fork.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

trap 'drop c1' EXIT

must "a labelled fork of ci runs true" boot incus exec ci -- /usr/local/bin/fork --name c1 -- true
name=$(labelled c1)
id=$(incus config get "$name" user.ws.uid)
must "the fork is ci-N, ci's, and holds the label" bash -c "[[ $name =~ ^ci-[0-9]+$ ]] &&
    [ \"\$(incus config get $name user.ws.parent)\" = ci ] && [ \"\$(incus config get $name user.ws.label)\" = c1 ]"
must "the fork's id is above ci's" test "$id" -gt 900001
must "the label again makes no fork" bash -c "$(declare -f boot guest_fork call)
    boot incus exec ci -- /usr/local/bin/fork --name c1 -- true && [ \"\$(guest_fork list | wc -l)\" = 1 ]"
must "the fork's device fork connects to its own directory as its id" bash -c "
    [ \"\$(incus config device get $name fork connect)\" = unix:/run/ws/guests/$name/fork.sock ] &&
    [ \"\$(incus config device get $name fork security.uid)\" = $id ]"
must "the fork's device ssh-agent connects to ci's directory as ci's id" bash -c "
    [ \"\$(incus config device get $name ssh-agent connect)\" = unix:/run/ws/guests/ci/ssh-agent.sock ] &&
    [ \"\$(incus config device get $name ssh-agent security.uid)\" = 900001 ]"
must "the fork's directory admits its id alone" test "$(stat -c '%a %u %g' "/run/ws/guests/$name")" = "710 0 $id"
must "the fork's root keeps ci's quota and reserves none" test \
    "$(zfs get -Hp -o value refquota,refreservation "ws/containers/$name" | paste -sd ' ')" = '25769803776 0'
must "the fork's Docker volume is ci's size and reserves none" test \
    "$(zfs get -Hp -o value refquota,refreservation "ws/custom/default_$name-docker" | paste -sd ' ')" = '8589934592 0'
must "the fork takes the profile ws-fork alone" test "$(incus list "^$name\$" --format csv --columns P)" = ws-fork
must "the fork's boot.autostart is unset" bash -c "out=\$(incus config get --expanded $name boot.autostart) && [ -z \"\$out\" ]"
must "the fork's hostname is its name" test "$(incus exec "$name" -- hostname)" = "$name"
must "the fork's machine-id is not ci's" test "$(incus exec "$name" -- cat /etc/machine-id)" != "$(incus exec ci -- cat /etc/machine-id)"
# shellcheck disable=SC2016 # the fork's shell expands the temporary directory
must "a commit in the fork is signed by ci's agent" incus exec "$name" -- bash -c 'cd "$(mktemp -d)" && git init -q &&
    git commit -q -S --allow-empty -m signed && git cat-file commit HEAD | grep -q ^gpgsig'
must "the fork's Docker holds no image, and ci's does" bash -c "out=\$(incus exec $name -- docker image ls -q) && [ -z \"\$out\" ] &&
    [ -n \"\$(incus exec ci -- docker image ls -q)\" ]"
