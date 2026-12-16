#!/bin/bash
# The host job's cases of what the guest main may reach, as root on the host after main's cloud-init
# (.github/workflows/README.md#the-host-job). A probe that must fail is paired with one that opens,
# as a drop proves nothing where nothing listens
# (ubuntu/roles/incus/README.md#the-bridges-filters).
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

# The NIC holds both ACLs. This runner's VPN is off, so ws-egress leaves no floor out of its drop,
# and ws_guest_out holds no floor to guard and names no ikeward0.
must "the guest's NIC holds both ACLs and drops the rest both ways" \
    bash -c "[ \"\$(incus config device get main eth0 security.acls)\" = ws-egress,ws-ingress ] &&
    [ \"\$(incus config device get main eth0 security.acls.default.egress.action)\" = drop ] &&
    [ \"\$(incus config device get main eth0 security.acls.default.ingress.action)\" = drop ]"
# no_peer holds where the ingress ACL lets in the tailnet and, of the slots' range, the host's
# bridge address alone, 10.99.2.1.
no_peer() {
    local acl
    acl=$(incus network acl show ws-ingress)
    grep -qF 100.64.0.0/10 <<<"$acl" &&
        [ "$(grep -oE 'source: 10\.99\..*' <<<"$acl" | sort -u)" = "source: 10.99.2.1" ]
}
must "the ingress ACL lets the tailnet in, and no peer" no_peer
must "ws-egress drops 10.0.0.0/8 whole, as this runner's VPN is off" \
    bash -c "incus network acl show ws-egress | grep -qF 10.0.0.0/8"
# no_bare_accept holds where the chain of main's frames accepts none by its port alone, as it would
# one in a VLAN tag, whose source no rule reads.
no_bare_accept() {
    local chain
    chain=$(nft list chain bridge incus in.main.eth0) && ! grep -qE '^\s*iifname "ws-main" accept$' <<<"$chain"
}
must "Incus accepts none of main's frames by its port alone" no_bare_accept
# no_vpn_rule holds where ws_guest_out's chain lists, and names no ikeward0.
no_vpn_rule() {
    local chain
    chain=$(nft list chain ip ws_guest_out forward) && ! grep -qF ikeward0 <<<"$chain"
}
must "ws_guest_out names no ikeward0, as this runner's VPN is off" no_vpn_rule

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

# main reaches the internet on the port that the drop below takes, and the host's sshd listens.
addr=$(ip -4 -o route get 1.1.1.1 | awk '{ for (i = 1; i < NF; i++) if ($i == "src") print $(i + 1) }') || addr=
echo "the host's address: ${addr:-none}"
internet() { opens main github.com 22 && opens main github.com 443; }
must "main opens github.com on 22 and on 443" internet
must "the host opens its own address on 22" opens host "$addr" 22
must "main cannot open the host's address on 22" closed main "$addr" 22
# The ingress ACL's allow of the host's bridge address.
must "the host opens main's address on 22" opens host 10.99.2.10 22

# outside NAME ADDR PORT: main cannot open Azure's service that the host opens. Where the host cannot
# either, main's probe proves nothing, and the case warns as a try.
outside() {
    if opens host "$2" "$3"; then
        must "main cannot open $1, which the host opens" closed main "$2" "$3"
    else
        try "the host opens $1, so that main's drop of it is tried" false
    fi
}
outside "Azure's metadata service" 169.254.169.254 80
outside "Azure's platform address" 168.63.129.16 80
