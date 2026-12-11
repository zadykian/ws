#!/bin/bash
# Two servers' files that clash are refused. With a second and a third server beside ws, each pair
# below clashes in one key: the cable, a slot or a port.
# mise bootstrap's plan must fail with the refusal of lab's file, which names the way out. A clash
# fails every unit's read, so mise stops before a change. The files go with the case, even on a
# failure.

set -eo pipefail
# shellcheck source=.github/client-conf.sh
. .github/client-conf.sh
# shellcheck source=.github/client-mise.sh
. .github/client-mise.sh

conf=/etc/ws
trap 'sudo rm -rf "$conf/servers/lab" "$conf/servers/box"' EXIT

# server NAME LINE...: NAME's file holds the lines, with a slot where they give none.
server() {
    conf_server=$1
    shift
    printf '%s\n' "$@" | conf_write "$conf"
    conf_server=ws
}

# refused WHY NAME: mise bootstrap's plan must fail, with WHY, and the way out of NAME's file.
refused() {
    status=0
    out=$(client_bootstrap plan 2>&1) || status=$?
    if [ "$status" = 0 ] || ! printf '%s\n' "$out" | grep -qF -e "$1"; then
        echo "::error::mise bootstrap's plan exited $status, printing '$out', where a failure and server $2's '$1' were due"
        exit 1
    fi
    printf '%s\n' "$out" | grep -qF "fix its file, or ws macos servers remove $2" || {
        echo "::error::mise bootstrap's plan named no way out of server $2's file: '$out'"
        exit 1
    }
}

server box 'WS_SLOT: 2' 'WS_CABLE_SERVICE: Box'
server lab 'WS_SLOT: 1' 'WS_CABLE_SERVICE: Lab'
refused "WS_CABLE_SERVICE names a cable, as server box's does" lab

sudo rm -rf "$conf/servers/box"
server lab 'WS_SLOT: 0'
refused "WS_SLOT=0 is server ws's slot too" lab

# Two cloud VMs behind one WS_REMOTE take one router port each.
server box 'WS_SLOT: 2' 'WS_TARGET: cloud' 'WS_REMOTE: localhost' 'WS_REMOTE_SSH_PORT: 22022'
server lab 'WS_SLOT: 1' 'WS_TARGET: cloud' 'WS_REMOTE: localhost' 'WS_REMOTE_SSH_PORT: 22022'
refused "WS_REMOTE_SSH_PORT=22022 is server box's too, behind WS_REMOTE localhost" lab

# A LAN host has no router port.
server lab 'WS_SLOT: 1' 'WS_REMOTE: localhost'
refused "has another target's key: WS_REMOTE" lab
