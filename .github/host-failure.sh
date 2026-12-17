#!/bin/bash
# What a failed host job leaves to read: the host's swap, its guest main, and each guest's failed
# units and sshd. Root runs it on the runner. A command may fail, as a guest may not exist, so the
# script goes on past one and exits 0.
set -u

show() {
    echo "::group::$*"
    "$@" 2>&1 | tail -n 400
    echo "::endgroup::"
}

# A reset of zram0 that the kernel refuses is read here: the swap on it, its size and its units.
# Their journal follows, as a status ends at ten lines, short of the generator's own error and
# of what started the setup unit again. The notifier's instances are what a failed unit starts.
show cat /proc/swaps
show cat /sys/block/zram0/disksize
show systemctl status --no-pager --full systemd-zram-setup@zram0.service dev-zram0.swap
show journalctl --no-pager -o short-precise -n 120 -u systemd-zram-setup@zram0.service \
    -u dev-zram0.swap -u 'ws-notify@*'
# The shares of root and the pool beside their floors, as the doctor's check disks-space reads them.
show /usr/local/bin/ws ubuntu host disks space
show df -h /
show incus list
show incus config show main --expanded
show incus exec main -- cloud-init status --long
show incus exec main -- tail -n 80 /var/log/cloud-init-output.log
show incus exec main -- ip -brief address
show incus exec main -- ip route
show incus exec main -- resolvectl status
show incus exec main -- resolvectl query github.com
show incus exec main -- curl -sS -m 10 -o /dev/null -w '%{http_code}\n' https://github.com
show incus network show incusbr0
show incus network acl show ws-egress
show incus network acl show ws-ingress
show nft list ruleset
show ufw status verbose
show journalctl -n 60 --no-pager -u incus.service
show journalctl -n 60 --no-pager -u caddy.service
# The host holds the guest due where the guest's plan does, and prints none of it.
show incus exec main -- sh -c '/usr/local/bin/ws ubuntu guest setup --plan --in-place 2>&1 | grep -v "^unchanged "'
# Each failed unit of a guest says why it failed, as the doctor's check guests names it alone.
for guest in main review; do
    show incus exec "$guest" -- systemctl --failed --no-pager
    # shellcheck disable=SC2016 # the guest's shell expands the list
    show incus exec "$guest" -- sh -c 'for unit in $(systemctl list-units --state=failed --no-legend --plain | cut -d " " -f 1); do
        systemctl status --no-pager --full -n 40 "$unit"
    done'
    # sshd's starts and reloads, as a setup that fails at ssh.service may leave no unit failed.
    show incus exec "$guest" -- journalctl --no-pager -o short-precise -n 120 -u ssh.service -u ssh.socket
done
exit 0
