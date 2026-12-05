#!/bin/bash
# The fork cases of claude's volume. ci holds the volume ci-claude, shifted, with no snapshot, and
# links claude's transcripts and login into it. A snapshot of ci leaves the volume out. A fork of ci
# writes a transcript through the link, which ci reads as root's, and the service's removal of the
# fork keeps both. A trap removes the snapshot, the fork and the file.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

file=/root/.claude/projects/ws-ci-vol
dataset=ws/custom/default_ci-claude
snapshot=ws-claude-check
cleanup() {
    incus snapshot delete ci "$snapshot" >/dev/null 2>&1 || true
    drop v1
    incus exec ci -- rm -f "$file" >/dev/null 2>&1 || true
}
trap cleanup EXIT

# device_key prints the key $2 of the device claude of the instance $1.
device_key() { incus config device get "$1" claude "$2"; }
# volume_snapshots lists the volume's snapshots by Incus and by ZFS, which print nothing for none.
volume_snapshots() {
    incus storage volume snapshot list ws ci-claude --format csv || return
    zfs list -H -t snapshot -r "$dataset" || return
}
# listed prints the names of the pool's custom volumes.
listed() { incus storage volume list ws type=custom --format csv --columns n; }

must "ci's device claude is its volume at /var/lib/ws/claude" bash -c "$(declare -f device_key)
    [ \"\$(device_key ci source)\" = ci-claude ] && [ \"\$(device_key ci path)\" = /var/lib/ws/claude ]"
must "the volume is shifted" test "$(incus storage volume get ws ci-claude security.shifted)" = true
must "a snapshot of ci is made" call incus snapshot create ci "$snapshot"
must "no snapshot holds the volume" bash -c "$(declare -f volume_snapshots)
    dataset=$dataset
    snapshots=\$(volume_snapshots) && [ -z \"\$snapshots\" ]"
must "the snapshot is deleted" call incus snapshot delete ci "$snapshot"
must "ci links its transcripts into the volume" test "$(call incus exec ci -- readlink /root/.claude/projects)" = /var/lib/ws/claude/projects
must "ci links its login into the volume" test \
    "$(call incus exec ci -- readlink /root/.claude/.credentials.json)" = /var/lib/ws/claude/.credentials.json
must "a fork of ci writes a transcript" boot incus exec ci -- /usr/local/bin/fork --name v1 -- sh -c "echo F > $file"
name=$(labelled v1)
must "the fork's device claude is ci's volume" test "$(device_key "$name" source)" = ci-claude
must "ci reads the file as root's" test "$(call incus exec ci -- sh -c "cat $file && stat -c %u $file" | paste -sd ' ')" = 'F 0'
must "the service removes the fork" boot incus exec ci -- /usr/local/bin/fork --name v1 --rm -- true
must "the fork is gone" bash -c "! incus info $name >/dev/null 2>&1"
must "the volume stays" bash -c "$(declare -f listed)
    listed | grep -qx ci-claude"
must "ci still reads the file" test "$(call incus exec ci -- cat "$file")" = F
