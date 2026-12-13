#!/bin/bash
# The host job's cases of Caddy, as root on the host after the names' cases. The runner is slot 2,
# so Caddy listens on 10.99.2.1 (ubuntu/roles/caddy/README.md#the-sites). CI joins no tailnet, so
# the host asks it, as a device of the tailnet would, by the name of the host's zone.
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

at=10.99.2.1
zone=$(cat /etc/hostname).internal
trap 'incus exec main -- systemctl stop ci-http.service || true' EXIT

# status NAME prints the HTTP status of https://NAME.ZONE at the slot address, under the host's root
# alone. An error of TLS or of the connection prints 000.
status() {
    curl --silent --output /dev/null --write-out '%{http_code}' --max-time 10 \
        --resolve "$1.$zone:443:$at" --cacert /etc/caddy/ws-root.crt "https://$1.$zone/" || true
}
# gives CODE NAME holds where NAME answers CODE. Where it does not, it prints the journal's end.
gives() {
    local got
    got=$(status "$2")
    [ "$got" = "$1" ] && return
    echo "$2.$zone gave $got, not $1"
    journalctl --unit caddy.service --no-pager --lines 20 || true
    return 1
}
# serving starts a page server on main's port 8080, on every address, and waits for it.
serving() {
    incus exec main -- systemd-run --unit=ci-http --working-directory=/tmp python3 -m http.server 8080 &&
        waits 30 incus exec main -- curl --silent --output /dev/null --max-time 2 http://127.0.0.1:8080/
}
# Caddy signs the zone's certificate as it starts, so the first case waits for it.
page() { [ "$(status 8080-main)" = 200 ]; }
first_page() { waits 30 page || gives 200 8080-main; }
# listens holds where Caddy listens on the slot address's 443 and its admin port alone, and no UDP.
listens() {
    [ "$(ss -Hlntp | awk '/"caddy"/ { print $4 }' | sort | tr '\n' ' ')" = "10.99.2.1:443 127.0.0.1:2019 " ] &&
        ! ss -Hlnup | grep -qF '"caddy"'
}
# https_rule holds where one rule of ufw lets HTTPS in on tailscale0, and to the slot address.
https_rule() {
    local rules
    rules=$(ufw show added | grep -E 'in on tailscale0 .*port 443( |$)') || return 1
    [ "$(wc -l <<<"$rules")" = 1 ] && grep -qF "in on tailscale0 to $at port 443 proto tcp " <<<"$rules"
}
# main_refused holds where main reaches the host but opens no TCP 443 at the slot address. A TLS
# probe would fail at Caddy's handshake too, as a URL of an address sends no name.
main_refused() {
    incus exec main -- true && ! incus exec main -- timeout 5 bash -c "exec 3<>/dev/tcp/$at/443"
}

must "main serves a page on its port 8080" serving
must "Caddy passes 8080-main to main's port 8080, under the host's root" first_page
must "a name of no machine gives 502" gives 502 8080-nomachine
must "a name of the zone with no port gives 404" gives 404 www
must "Caddy listens on the slot address's TCP 443 and its admin port alone" listens
must "ufw lets HTTPS in from the tailnet to the slot address alone" https_rule
must "main does not reach Caddy" main_refused
