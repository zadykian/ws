#!/bin/bash
# The second server's removal: its files and the lines of its host and guests in known_hosts go,
# and ws's stay.

set -eo pipefail
# shellcheck source=.github/client-mise.sh
. .github/client-mise.sh

servers=/etc/ws/servers

# known_hosts holds an entry for each server's host, under host.NAME, and for its guest main, under
# main.NAME, as ssh's first connections write them.
ssh-keygen -q -t ed25519 -N '' -C lab -f "$RUNNER_TEMP/host-key" </dev/null
key=$(cut -d ' ' -f 1,2 "$RUNNER_TEMP/host-key.pub")
printf '%s %s\n' host.lab "$key" main.lab "$key" host.ws "$key" main.ws "$key" >>~/.ssh/known_hosts

ws macos servers remove lab </dev/null || {
    echo '::error::ws macos servers remove lab failed'
    exit 1
}

fail=0
gone() {
    echo "::error::$1"
    fail=1
}
[ ! -e "$servers/lab" ] || gone "$servers/lab is still there"
[ -f "$servers/ws/values.yml" ] || gone "the server ws's values.yml is gone"
! grep -qx -e 'Host lab' -e 'Host host.lab' /etc/ws/ssh_config || gone "/etc/ws/ssh_config still has a Host of lab"
grep -qx 'Host ws' /etc/ws/ssh_config || gone "/etc/ws/ssh_config lost its Host ws"
grep -qx 'Host host.ws' /etc/ws/ssh_config || gone "/etc/ws/ssh_config lost its Host host.ws"
! ssh-keygen -F host.lab >/dev/null || gone "known_hosts still has host.lab"
! ssh-keygen -F main.lab >/dev/null || gone "known_hosts still has main.lab"
ssh-keygen -F host.ws >/dev/null || gone "known_hosts lost host.ws"
ssh-keygen -F main.ws >/dev/null || gone "known_hosts lost main.ws"
[ "$(ws macos servers list | awk 'NR > 1 { print $1 }')" = ws ] || gone "ws macos servers lists more than ws"
[ "$fail" = 0 ] || exit 1

client_bootstrap plan --detailed-exitcode || {
    echo "::error::the plan with ws alone exited $?, not 0"
    exit 1
}
