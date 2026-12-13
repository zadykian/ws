#!/bin/bash
# ws macos servers add reads a volume by diskutil: a FAT volume labelled CIDATA passes. One of
# another label, a folder inside the volume and the volume's device node are refused. The add then
# stops before any write: this build is no release's, and a release's build finds no
# ~/.ssh/ws-auth.pub before seward's case. So it proves diskutil's keys on macOS, and writes
# nothing.

set -eo pipefail

# The real path, as diskutil names the mount by it, and macOS's temporary directory is under a link.
tmp=$(cd "$(mktemp -d)" && pwd -P)

# finish detaches each volume, and removes the images.
finish() {
    local mount
    for mount in "$tmp"/mnt-*; do
        hdiutil detach -force "$mount" >/dev/null 2>&1 || true
    done
    rm -rf "$tmp"
}
trap finish EXIT

# volume LABEL: attaches a new FAT image labelled LABEL at $tmp/mnt-LABEL.
volume() {
    hdiutil create -quiet -size 8m -fs MS-DOS -volname "$1" -o "$tmp/$1.dmg"
    mkdir "$tmp/mnt-$1"
    hdiutil attach -quiet -nobrowse -mountpoint "$tmp/mnt-$1" "$tmp/$1.dmg"
}

# refused PATH WHY...: servers add on PATH must exit 1, with one of the WHYs in what it prints.
refused() {
    at=$1
    shift
    status=0
    out=$(ws macos servers add lab2 --volume "$at" </dev/null 2>&1) || status=$?
    for why; do
        if [ "$status" = 1 ] && printf '%s\n' "$out" | grep -qF -e "$why"; then
            return 0
        fi
    done
    echo "::error::servers add --volume $at exited $status, printing '$out', where 1 and one of '$*' were due"
    exit 1
}

volume CIDATA
volume OTHER
mkdir "$tmp/mnt-CIDATA/sub"
refused "$tmp/mnt-CIDATA" "no release's build" "ws-auth.pub is missing"
refused "$tmp/mnt-OTHER" "is not a FAT volume labelled CIDATA"
refused "$tmp/mnt-CIDATA/sub" "is inside volume CIDATA" "is not a FAT volume labelled CIDATA"
# diskutil answers for a device node with the volume's mount point, so the node is refused as inside
# it, whatever diskutil answers for a folder.
refused "$(df "$tmp/mnt-CIDATA" | awk 'NR == 2 { print $1 }')" "is inside volume CIDATA"
[ ! -e "$tmp/mnt-CIDATA/user-data" ] || {
    echo "::error::servers add wrote user-data, though it refused"
    exit 1
}
[ ! -e /etc/ws/servers/lab2 ] || {
    echo "::error::servers add wrote lab2's file, though it refused"
    exit 1
}
