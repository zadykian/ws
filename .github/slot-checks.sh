#!/bin/bash
# The host job's cases of the host's slot, as root on the host after main's cloud-init
# (ubuntu/roles/incus/README.md#the-hosts-slot). The last ask what the tailnet reaches at its
# address.
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

must "main's NIC routes its address in slot 2 alone" \
    bash -c "[ \"\$(incus config device get main eth0 ipv4.routes)\" = 10.99.2.10/32 ]"
must "main's eth0 holds its address in slot 2" \
    bash -c "incus exec main -- ip -4 -o addr show dev eth0 | grep -qF 10.99.2.10/32"
must "the host names main by its address in slot 2" \
    bash -c "getent hosts main.\$(cat /etc/hostname) | grep -q '^10.99.2.10 '"
must "the host answers its names to the tailnet alone" "$(dirname "$0")/names-checks.sh"
must "Caddy serves main's port to the tailnet alone" "$(dirname "$0")/caddy-checks.sh"
