#!/bin/bash
# A second server, lab, a cloud VM, beside ws on the LAN.

set -eo pipefail
# shellcheck source=.github/client-conf.sh
. .github/client-conf.sh
# shellcheck source=.github/client-mise.sh
. .github/client-mise.sh

conf=/etc/ws

conf_server=lab
printf '%s\n' 'WS_SLOT: 1' 'WS_TARGET: cloud' 'WS_REMOTE: localhost' 'WS_REMOTE_SSH_PORT: 22022' |
    conf_write "$conf"
conf_server=ws

client_bootstrap || {
    echo '::error::mise bootstrap with lab failed'
    exit 1
}
client_bootstrap plan --detailed-exitcode || {
    echo "::error::the plan after the bootstrap with lab exited $?, not 0"
    exit 1
}

# end_of HOST prints the HostName and Port that ssh gives HOST: its fallback, as the runner has no
# tailnet. host.lab's port is its own, apart from the guests' 22, so the order of the blocks shows.
end_of() { ssh -T -G "$1" | awk '$1 == "hostname" { h = $2 } $1 == "port" { p = $2 } END { print h ":" p }'; }
[ "$(end_of host.lab)" = localhost:22022 ] && [ "$(end_of host.ws)" = ws.local:22 ] || {
    echo "::error::ssh -G gives host.lab '$(end_of host.lab)' and host.ws '$(end_of host.ws)', not localhost:22022 and ws.local:22"
    exit 1
}
[ "$(end_of lab)" = main.lab:22 ] || {
    echo "::error::ssh -G gives lab '$(end_of lab)', not its guest main at main.lab:22"
    exit 1
}

# listed NAME prints the row of the server NAME in ws macos servers list, its blanks as one.
listed() { ws macos servers list | awk -v n="$1" '$1 == n { $1 = $1; print }'; }
[ "$(listed ws)" = 'ws lan 0 offline -' ] && [ "$(listed lab)" = 'lab cloud 1 offline -' ] || {
    echo "::error::ws macos servers lists '$(listed ws)' and '$(listed lab)'; it gives:"
    ws macos servers list
    exit 1
}

client_mark
client_bootstrap || {
    echo '::error::a second mise bootstrap with lab failed'
    exit 1
}
calls=$(client_calls)
if [ "$calls" != 0 ]; then
    echo "::error::a second mise bootstrap with lab called sudo $calls times, not once"
    exit 1
fi
client_bootstrap plan --detailed-exitcode || {
    echo "::error::the plan with lab exited $?, not 0"
    exit 1
}
