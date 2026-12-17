#!/bin/bash
# ws's server file: a LAN host, at slot 0.

set -eo pipefail
# shellcheck source=.github/client-conf.sh
. .github/client-conf.sh

mkdir -p ~/.ssh
printf '%s\n' 'WS_TARGET: lan' | conf_write /etc/ws
# A config of the user's own, which mise bootstrap keeps a copy of as it adds the Include.
if [ ! -e ~/.ssh/config ]; then
    printf 'Host *\n    ServerAliveInterval 60\n' >~/.ssh/config
    chmod 600 ~/.ssh/config
fi
