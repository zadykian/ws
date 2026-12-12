#!/bin/bash
# The fork cases of claude's volume, which a snapshot of main leaves out, and which a fork of main writes
# through main's links.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

file=/root/.claude/projects/ws-ci-vol
dataset=ws/custom/default_main-claude
snapshot=ws-claude-check
cleanup() {
    incus snapshot delete main "$snapshot" >/dev/null 2>&1 || true
    drop v1
    incus exec main -- rm -f "$file" >/dev/null 2>&1 || true
}
trap cleanup EXIT

# gone holds where Incus holds no instance $1.
gone() { ! incus info "$1" >/dev/null 2>&1; }
# kept holds where the pool lists the custom volume $1.
kept() {
    local out
    out=$(incus storage volume list ws type=custom --format csv --columns n) && grep -qx -- "$1" <<<"$out"
}

must "main's device claude is its volume at /var/lib/ws/claude" \
    device_is main claude source main-claude path /var/lib/ws/claude
must "the volume is shifted" test "$(incus storage volume get ws main-claude security.shifted)" = true
snapshot_leaves_out main-claude "$dataset" "$snapshot"
must "main links its transcripts into the volume" test "$(call incus exec main -- readlink /root/.claude/projects)" = /var/lib/ws/claude/projects
must "main links its login into the volume" test \
    "$(call incus exec main -- readlink /root/.claude/.credentials.json)" = /var/lib/ws/claude/.credentials.json
must "a fork of main writes a transcript" boot incus exec main -- /usr/local/bin/fork --label v1 -- sh -c "echo F > $file"
name=$(labelled v1)
must "the fork's device claude is main's volume" device_is "$name" claude source main-claude
must "main reads the file as root's" test "$(call incus exec main -- sh -c "cat $file && stat -c %u $file" | paste -sd ' ')" = 'F 0'
must "the service removes the fork" boot incus exec main -- /usr/local/bin/fork --label v1 --rm -- true
must "the fork is gone" gone "$name"
must "the volume stays" kept main-claude
must "main still reads the file" test "$(call incus exec main -- cat "$file")" = F
