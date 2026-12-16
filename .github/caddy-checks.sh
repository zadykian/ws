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

# built holds where /usr/bin/caddy is ws's build, with its DNS modules, and the package's own stands
# beside it by dpkg's diversion.
built() {
    local modules
    modules=$(caddy list-modules) && grep -qx dns.providers.cloudflare <<<"$modules" &&
        grep -qx dynamic_dns <<<"$modules" && [ "$(dpkg-divert --truename /usr/bin/caddy)" = /usr/bin/caddy.deb ] &&
        [ -x /usr/bin/caddy.deb ]
}
# status NAME [PATH] prints the HTTP status of https://NAME.ZONE/PATH at the slot address, under
# the host's root alone. An error of TLS or of the connection prints 000.
status() {
    curl --silent --output /dev/null --write-out '%{http_code}' --max-time 10 \
        --resolve "$1.$zone:443:$at" --cacert /etc/caddy/ws-root.crt "https://$1.$zone/${2:-}" || true
}
# gives CODE NAME [PATH] holds where NAME's PATH answers CODE. Where it does not, it prints the
# journal's end.
gives() {
    local got
    got=$(status "$2" "${3:-}")
    [ "$got" = "$1" ] && return
    echo "$2.$zone/${3:-} gave $got, not $1"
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
# SigNoz's route passes its name to the UI's port, which serves SigNoz's API too.
readyz=api/v2/readyz
ui() { [ "$(status signoz $readyz)" = 200 ]; }
ui_ready() { waits 60 ui || gives 200 signoz $readyz; }
# asked SITE MODE DEST prints the status of SigNoz's readyz to a request as a browser sends it.
# Its Sec-Fetch headers say that a page of SITE asked in MODE for DEST.
asked() {
    curl --silent --output /dev/null --write-out '%{http_code}' --max-time 10 --header "Sec-Fetch-Site: $1" \
        --header "Sec-Fetch-Mode: $2" --header "Sec-Fetch-Dest: $3" --resolve "signoz.$zone:443:$at" \
        --cacert /etc/caddy/ws-root.crt "https://signoz.$zone/$readyz" || true
}
# foreign_refused holds where Caddy refuses another site's fetch of SigNoz's API, and passes a
# link's page load and the UI's own fetch.
foreign_refused() {
    [ "$(asked same-site cors empty)" = 403 ] && [ "$(asked cross-site no-cors empty)" = 403 ] &&
        [ "$(asked cross-site navigate document)" = 200 ] && [ "$(asked same-origin cors empty)" = 200 ]
}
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
# main_no_ui holds where main's request for SigNoz's UI by its name, with no check of the
# certificate, gets no answer.
main_no_ui() {
    incus exec main -- true && ! incus exec main -- curl --silent --insecure --output /dev/null --max-time 5 \
        --resolve "signoz.$zone:443:$at" "https://signoz.$zone/$readyz"
}

must "caddy is ws's build, with its DNS modules, beside the package's" built
must "main serves a page on its port 8080" serving
must "Caddy passes 8080-main to main's port 8080, under the host's root" first_page
must "a name of no machine gives 502" gives 502 8080-nomachine
must "a name of the zone with no port gives 404" gives 404 www
must "Caddy passes signoz.HOST.internal to SigNoz's UI, under the host's root" ui_ready
must "Caddy refuses another site's page a request to SigNoz's UI" foreign_refused
must "Caddy listens on the slot address's TCP 443 and its admin port alone" listens
must "ufw lets HTTPS in from the tailnet to the slot address alone" https_rule
must "main does not reach Caddy" main_refused
must "main does not reach SigNoz's UI by its name" main_no_ui
