#!/bin/bash
# ws macos servers remove lab drops the second server from the Mac. Its directory, ssh host and
# known_hosts entry go, and ws's stay. remove runs mise bootstrap, as setup runs it. The bootstrap
# takes lab's host out of /etc/ws/ssh_config. The runner has no fnox key file, so remove leaves
# lab's secrets key and deploy key to the user, and asks lab for no hostname. lab holds no keys of
# ikeward, so remove leaves ikeward alone. remove refuses a name with no file, and the Mac's last
# server. Then the plan exits 0.

set -eo pipefail
# shellcheck source=.github/client-mise.sh
. .github/client-mise.sh

servers=/etc/ws/servers

# fails WHY ARG...: ws macos servers remove ARG... must exit 1, with WHY in what it prints.
fails() {
    why=$1
    shift
    status=0
    out=$(ws macos servers remove "$@" 2>&1) || status=$?
    if [ "$status" != 1 ] || ! printf '%s\n' "$out" | grep -qF -e "$why"; then
        echo "::error::ws macos servers remove $* exited $status, printing '$out', where 1 and '$why' were due"
        exit 1
    fi
}
fails 'no server named box in' box

# known_hosts holds an entry for each server, as ssh's first connection writes it.
ssh-keygen -q -t ed25519 -N '' -C lab -f "$RUNNER_TEMP/host-key" </dev/null
key=$(cut -d ' ' -f 1,2 "$RUNNER_TEMP/host-key.pub")
printf '%s %s\n' lab "$key" ws "$key" >>~/.ssh/known_hosts

ws macos servers remove lab </dev/null | tee "$RUNNER_TEMP/remove.out" || {
    echo '::error::ws macos servers remove lab failed'
    exit 1
}
grep -qx 'removed lab' "$RUNNER_TEMP/remove.out" || {
    echo '::error::ws macos servers remove lab did not say it removed lab'
    exit 1
}
# The runner has no fnox key file, so the secrets' part of remove is left by hand, before any ssh.
grep -q "^By hand: this Mac has no fnox key, .*: from a Mac that has one, drop the secrets key and deploy key of lab's hostname from the secrets" \
    "$RUNNER_TEMP/remove.out" || {
    echo "::error::ws macos servers remove lab did not leave the secrets' secrets key by hand"
    exit 1
}

# lab's file holds no keys of ikeward, so remove goes as before, and says nothing of it.
! grep -qi ikeward "$RUNNER_TEMP/remove.out" || {
    echo "::error::ws macos servers remove lab, whose file holds no keys of ikeward, printed of ikeward"
    exit 1
}

fail=0
gone() {
    echo "::error::$1"
    fail=1
}
[ ! -e "$servers/lab" ] || gone "$servers/lab is still there"
[ -f "$servers/ws/values.yml" ] || gone "the server ws's values.yml is gone"
! grep -qx 'Host lab' /etc/ws/ssh_config || gone "/etc/ws/ssh_config still has a Host lab"
grep -qx 'Host ws' /etc/ws/ssh_config || gone "/etc/ws/ssh_config lost its Host ws"
! ssh-keygen -F lab >/dev/null || gone "known_hosts still has lab"
ssh-keygen -F ws >/dev/null || gone "known_hosts lost ws"
[ "$(ws macos servers list | awk 'NR > 1 { print $1 }')" = ws ] || gone "ws macos servers lists more than ws"
[ "$fail" = 0 ] || exit 1

fails "ws is the Mac's one server: with none, the bootstrap takes the Mac for a stray WS_SERVERS, so remove leaves it" ws
client_bootstrap plan --detailed-exitcode || {
    echo "::error::the plan with ws alone exited $?, not 0"
    exit 1
}
