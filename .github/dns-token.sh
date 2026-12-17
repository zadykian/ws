#!/bin/bash
# Seals the DNS token of the host job's Caddy into the file that its argument names, as the runner.
# The token comes in WS_CI_DNS_TOKEN, the secret of the environment dns, which this step alone
# reads. So no later step holds it in the clear. host-checks.sh takes the file after the first
# setup, which runs with no token (.github/workflows/README.md#the-dns-token-of-ci).
set -euo pipefail

sealed=${1:?usage: dns-token.sh SEALED}
token=${WS_CI_DNS_TOKEN:-}
unset WS_CI_DNS_TOKEN
[ -n "$token" ] || {
    echo "the secret WS_CI_DNS_TOKEN is empty" >&2
    exit 1
}
# printf is the shell's own, so no argument holds the token.
printf %s "$token" | sudo systemd-creds encrypt --with-key=host --name=ws-dns-token - "$sealed"
