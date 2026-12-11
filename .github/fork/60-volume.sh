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

# gone holds where Incus holds no instance $1.
gone() { ! incus info "$1" >/dev/null 2>&1; }
# kept holds where the pool lists the custom volume $1.
kept() {
    local out
    out=$(incus storage volume list ws type=custom --format csv --columns n) && grep -qx -- "$1" <<<"$out"
}

must "ci's device claude is its volume at /var/lib/ws/claude" \
    device_is ci claude source ci-claude path /var/lib/ws/claude
must "the volume is shifted" test "$(incus storage volume get ws ci-claude security.shifted)" = true
snapshot_leaves_out ci-claude "$dataset" "$snapshot"
must "ci links its transcripts into the volume" test "$(call incus exec ci -- readlink /root/.claude/projects)" = /var/lib/ws/claude/projects
must "ci links its login into the volume" test \
    "$(call incus exec ci -- readlink /root/.claude/.credentials.json)" = /var/lib/ws/claude/.credentials.json
must "a fork of ci writes a transcript" boot incus exec ci -- /usr/local/bin/fork --label v1 -- sh -c "echo F > $file"
name=$(labelled v1)
must "the fork's device claude is ci's volume" device_is "$name" claude source ci-claude
must "ci reads the file as root's" test "$(call incus exec ci -- sh -c "cat $file && stat -c %u $file" | paste -sd ' ')" = 'F 0'
must "the service removes the fork" boot incus exec ci -- /usr/local/bin/fork --label v1 --rm -- true
must "the fork is gone" gone "$name"
must "the volume stays" kept ci-claude
must "ci still reads the file" test "$(call incus exec ci -- cat "$file")" = F
