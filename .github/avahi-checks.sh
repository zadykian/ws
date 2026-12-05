#!/bin/bash
# The host job's cases of avahi, which host-checks.sh runs once the bridge exists. avahi runs on
# ws's file, joins mDNS's group on the uplink and not on the guests' bridge, and ufw's stock rules
# pass UDP 5353 to the groups. ubuntu/roles/base/README.md#the-hosts-name
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

uplink=$(ip -4 route show default | awk '{ print $5; exit }')

must "avahi runs, is enabled and listens on mDNS's port" \
    bash -c "systemctl is-active avahi-daemon && systemctl is-enabled avahi-daemon && ss -Hlnup 'sport = :5353' | grep -qF avahi-daemon"
must "avahi joins mDNS's group on the uplink" bash -c "ip maddr show dev '$uplink' | grep -qF 224.0.0.251"
must "avahi leaves the guests' bridge out of mDNS's group" bash -c "! ip maddr show dev incusbr0 | grep -qF 224.0.0.251"
must "ufw's stock rules pass UDP 5353 to mDNS's groups" \
    bash -c "grep -qF -e '-d 224.0.0.251 --dport 5353 -j ACCEPT' /etc/ufw/before.rules && grep -qF -e '-d ff02::fb --dport 5353 -j ACCEPT' /etc/ufw/before6.rules"
