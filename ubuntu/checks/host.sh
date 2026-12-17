#!/bin/bash
# The real machine's checks of the host's own state, as root on the host: ubuntu/checks/README.md.
# Run as
#
#   host.sh [CHECK...]
#
# CHECK is a check's number on the page. 6 is snapshots. 7 is forwarding with no br_netfilter. 8
# is the host's ports and ufw. Without one, it runs each. It prints a line a check, ok or FAIL,
# and exits 1 where any fails. It changes nothing.
# The checks that drive the guests are in guests.sh.
set -uo pipefail

fails=0
ws=/usr/local/bin/ws

pass() { printf 'ok   %s\n' "$1"; }
fail() {
    printf 'FAIL %s: %s\n' "$1" "$2"
    fails=$((fails + 1))
}

# check runs the command and prints ok where it succeeds, else FAIL with the last line it printed.
check() {
    local name=$1 out
    shift
    if out=$("$@" 2>&1); then pass "$name"; else fail "$name" "$(printf '%s' "$out" | tail -n 1)"; fi
}

# guests prints the name of each guest of the host's list, a line each.
guests() { "$ws" ubuntu host guests list | awk -F'\t' 'NF == 3 { print $1 }'; }

snapshots() {
    local n
    n=$(incus snapshot list "$1" --format csv | wc -l)
    [ "$n" -ge 2 ] || {
        echo "the guest $1 holds $n snapshots: take a second one, as the page says"
        return 1
    }
}

check6() {
    local g
    for g in $(guests); do check "6 the guest $g holds two snapshots at least" snapshots "$g"; done
}

forwards_ipv4() { [ "$(sysctl -n net.ipv4.ip_forward)" = 1 ]; }

no_netfilter() { ! lsmod | grep -q '^br_netfilter' && [ ! -e /proc/sys/net/bridge ]; }

check7() {
    check "7 no br_netfilter is loaded" no_netfilter
    check "7 IPv4 forwards" forwards_ipv4
    check "7 the guests' way out is loaded" nft list table ip ws_guest_out
    check "7 the bridge is up" bash -c "ip -br link show incusbr0 | grep -q ' UP '"
    check "7 the table of the tailnet's ports is loaded" nft list table ip ws_caddy
}

# allowed prints each allow rule of ufw's that no role of ws's opens. The roles open SSH,
# Tailscale's port, DHCP on the bridge, Docker's networks to the resolver and OTLP, and the
# tailnet to Caddy. They route the tailnet to the guests and the VPN.
allowed() {
    ufw show added | grep -E '^ufw (allow|route allow)' |
        grep -vE 'ufw allow (22/tcp|in on incusbr0 .*port 67|in on (docker0|br-\+) to [0-9.]+ port (53|4317)|in on tailscale0 to any port 443 proto tcp( |$)|41641/udp)' |
        grep -vE "ufw route allow (in on incusbr0|in on tailscale0 out on (incusbr0|ikeward0)( comment '[^']*')?$)" || true
}

stray_rules() {
    local rules
    rules=$(allowed)
    [ -z "$rules" ] || {
        printf '%s\n' "$rules" | head -n 3
        return 1
    }
}

# public_listeners prints each socket that listens on every address or on the uplink's. It leaves
# out SSH, the DHCP client, tailscaled's UDP port, Caddy's 443, which ufw opens on tailscale0 alone,
# and avahi's UDP sockets, which answer mDNS. A socket on a bridge's address, as Incus's dnsmasq or
# the collector's, is the bridge's alone.
public_listeners() {
    local uplink
    uplink=$(ip -4 route show default | awk '{ print $5; exit }')
    uplink=$(ip -4 -o addr show dev "$uplink" | awk '{ split($4, a, "/"); print a[1]; exit }')
    ss -Hlntup | awk -v up="$uplink" '
        { n = split($5, a, ":"); h = substr($5, 1, length($5) - length(a[n]) - 1)
          if ($1 == "udp" && a[n] == 41641) next
          if ($1 == "tcp" && a[n] == 443 && $0 ~ /users:\(\("caddy"/) next
          if ($1 == "udp" && a[n] == 5353 && $0 ~ /users:\(\("avahi-daemon"/) next
          if (h == "*" || h == "0.0.0.0" || h == "[::]" || h == up) print $1, $5 }' |
        grep -vE ' [^ ]*:(22|68)$' || true
}

check8() {
    local out
    check "8 ufw holds no allow that ws's roles do not open" stray_rules
    out=$(public_listeners)
    if [ -z "$out" ]; then pass "8 nothing listens beyond SSH, Tailscale, Caddy and avahi"; else
        fail "8 nothing listens beyond SSH, Tailscale, Caddy and avahi" "$(printf '%s' "$out" | head -n 3 | tr '\n' ';')"
    fi
}

main() {
    local arg all=(6 7 8)
    [ $# -gt 0 ] || set -- "${all[@]}"
    for arg in "$@"; do
        case $arg in
        6) check6 ;;
        7) check7 ;;
        8) check8 ;;
        *)
            echo "host.sh: no check $arg here" >&2
            exit 2
            ;;
        esac
    done
    [ "$fails" -eq 0 ]
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
