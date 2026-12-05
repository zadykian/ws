#!/bin/bash
# The host job's cases of the host's slot, as root on the host after ci's cloud-init
# (.github/workflows/host.md). The host's WS_SLOT is 2, and ci holds 10.99.2.10 in it, as its
# address on the bridge ends in .10. The host names it ci.HOSTNAME (ubuntu/roles/incus/tailnet.md).
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

must "ci's NIC routes its tunnel's address and its address in slot 2" \
    bash -c "[ \"\$(incus config device get ci eth0 ipv4.routes)\" = 10.99.1.1/32,10.99.2.10/32 ]"
must "ci's eth0 holds its address in slot 2" \
    bash -c "incus exec ci -- ip -4 -o addr show dev eth0 | grep -qF 10.99.2.10/32"
must "ufw routes tailscale0 out the bridge" \
    bash -c "ufw show added | grep -qE 'route allow in on tailscale0 out on incusbr0'"
must "the host names ci by its address in slot 2" \
    bash -c "getent hosts ci.\$(cat /etc/hostname) | grep -q '^10.99.2.10 '"
