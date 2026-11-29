#!/bin/bash
# What a failed host job leaves to read of its guest ci. Run as root on the runner, after a case
# failed. It prints cloud-init's state and log, and what the guest holds and reaches of the
# network. Then the rules around the guest: its NIC's ACLs, Incus's tables and ufw's. A command
# may fail, as the guest may not exist, so the script goes on past one and exits 0.
set -u

show() {
    echo "::group::$*"
    "$@" 2>&1 | tail -n 400
    echo "::endgroup::"
}

show incus list
show incus config show ci --expanded
show incus exec ci -- cloud-init status --long
show incus exec ci -- tail -n 80 /var/log/cloud-init-output.log
show incus exec ci -- ip -brief address
show incus exec ci -- ip route
show incus exec ci -- resolvectl status
show incus exec ci -- resolvectl query github.com
show incus exec ci -- curl -sS -m 10 -o /dev/null -w '%{http_code}\n' https://github.com
show incus network show incusbr0
show incus network acl show ws-egress
show incus network acl show ws-ingress
show nft list ruleset
show ufw status verbose
show journalctl -n 60 --no-pager -u incus.service
exit 0
