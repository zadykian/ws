#!/bin/bash
# A second server, lab, at slot 1. mise bootstrap must give ssh a host of its own for lab, and ws's
# stays. ws macos servers list must list both.
# A second bootstrap must call sudo not once, and setup's plan with both servers must exit 0.

set -eo pipefail
# shellcheck source=.github/client-conf.sh
. .github/client-conf.sh
# shellcheck source=.github/client-mise.sh
. .github/client-mise.sh

conf=/etc/ws

conf_server=lab
printf '%s\n' 'WS_SLOT: 1' | conf_write "$conf"
conf_server=ws

client_bootstrap || {
    echo '::error::mise bootstrap with lab failed'
    exit 1
}
client_bootstrap plan --detailed-exitcode || {
    echo "::error::the plan after the bootstrap with lab exited $?, not 0"
    exit 1
}

# fallback_of NAME prints the HostName that ssh gives NAME: its fallback, as the runner has no tailnet.
fallback_of() { ssh -T -G "$1" | awk '$1 == "hostname" { print $2 }'; }
[ "$(fallback_of lab)" = lab.local ] && [ "$(fallback_of ws)" = ws.local ] || {
    echo "::error::ssh -G gives lab '$(fallback_of lab)' and ws '$(fallback_of ws)', not lab.local and ws.local"
    exit 1
}

# listed NAME prints the row of the server NAME in ws macos servers list, its blanks as one.
listed() { ws macos servers list | awk -v n="$1" '$1 == n { $1 = $1; print }'; }
[ "$(listed ws)" = 'ws lan 0 offline' ] && [ "$(listed lab)" = 'lab lan 1 offline' ] || {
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
