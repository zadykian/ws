#!/bin/bash
# The host job's cases of what the guest ci may reach, as root on the host after ci's cloud-init
# (.github/workflows/host.md). The ACLs drop the host's addresses, the private ranges and Azure's
# services. A probe that must fail is paired with one that opens, as a drop proves nothing where
# nothing listens (ubuntu/roles/incus/README.md#the-bridge).
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

# The NIC holds both ACLs, and the VPN's ACL drops what ws-egress drops, as this runner has no
# profile. No forward leaves by the host's VPN either: the drop ends ws_guest_out.
must "the guest's NIC holds both ACLs and drops the rest both ways" \
    bash -c "[ \"\$(incus config device get ci eth0 security.acls)\" = ws-egress,ws-ingress ] &&
    [ \"\$(incus config device get ci eth0 security.acls.default.egress.action)\" = drop ] &&
    [ \"\$(incus config device get ci eth0 security.acls.default.ingress.action)\" = drop ]"
must "the ingress ACL lets the guest's tunnel peer in" bash -c "incus network acl show ws-ingress | grep -qF 10.99.1.2"
must "the ingress ACL lets the tailnet in" bash -c "incus network acl show ws-ingress | grep -qF 100.64.0.0/10"
must "the VPN's egress ACL is made, with no floor out of its drop" \
    bash -c "incus network acl show ws-egress-vpn | grep -qF 10.0.0.0/8"
must "ws_guest_out ends with the drop out ikeward0" \
    bash -c "nft list chain ip ws_guest_out forward | grep -v '^[[:space:]]*}' | grep . | tail -n 1 | grep -qx '[[:space:]]*oifname \"ikeward0\" drop'"

# opens WHERE ADDR PORT opens a TCP connection from the host or from the guest WHERE, in 5 seconds.
opens() {
    local where=$1
    shift
    if [ "$where" = host ]; then
        timeout 5 bash -c "exec 3<>/dev/tcp/$1/$2"
    else
        incus exec "$where" -- timeout 5 bash -c "exec 3<>/dev/tcp/$1/$2"
    fi
}
closed() { ! opens "$@"; }

# ci reaches the internet on the port that the drop below takes, and the host's sshd listens.
addr=$(ip -4 -o route get 1.1.1.1 | awk '{ for (i = 1; i < NF; i++) if ($i == "src") print $(i + 1) }') || addr=
echo "the host's address: ${addr:-none}"
internet() { opens ci github.com 22 && opens ci github.com 443; }
must "ci opens github.com on 22 and on 443" internet
must "the host opens its own address on 22" opens host "$addr" 22
must "ci cannot open the host's address on 22" closed ci "$addr" 22
# The host's allow of its own bridge address, and the route to ci's address in the host's slot.
must "the host opens ci's address in its slot on 22" opens host 10.99.2.10 22

# outside NAME ADDR PORT: ci cannot open Azure's service that the host opens. Where the host cannot
# either, ci's probe proves nothing, and the case warns as a try.
outside() {
    if opens host "$2" "$3"; then
        must "ci cannot open $1, which the host opens" closed ci "$2" "$3"
    else
        try "the host opens $1, so that ci's drop of it is tried" false
    fi
}
outside "Azure's metadata service" 169.254.169.254 80
outside "Azure's platform address" 168.63.129.16 80
