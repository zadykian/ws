#!/bin/bash
# The host job's cases of Caddy, as root on the host after the slot's. A device of
# the tailnet asks Caddy at the host's tailnet address. CI joins no tailnet, so the host asks it on
# loopback, by the same names of its zone (ubuntu/roles/caddy/README.md#the-sites). Last, a device
# of the job's own opens a guest's ports across a link (ubuntu/roles/caddy/README.md#the-ports).
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"
# shellcheck source=.github/alpine.sh
. "$(dirname "$0")/alpine.sh"

at=127.0.0.1
bridge=10.99.2.1
zone=$(cat /etc/hostname).zadykian.work
roots=$(dirname "$0")/le-staging-roots.pem
# The device is a namespace at the far end of a link, of addresses that no network routes.
link=ws-ci0
link_at=192.0.2.1
link_rule=(allow in on "$link" to any port 443 proto tcp)
# tidy takes away what the cases made, so that each later plan finds no change of theirs.
tidy() {
    incus exec main -- systemctl stop ci-http.service || true
    docker rm --force ws-ci-published || true
    nft destroy table ip ws_caddy_ci || true
    ufw delete "${link_rule[@]}" || true
    ip link delete "$link" || true
    ip netns delete ws-dev || true
}
trap tidy EXIT

# built holds where /usr/bin/caddy is ws's build, with its DNS modules, and the package's own stands
# beside it by dpkg's diversion.
built() {
    local modules
    modules=$(caddy list-modules) && grep -qx dns.providers.cloudflare <<<"$modules" &&
        grep -qx dynamic_dns <<<"$modules" && [ "$(dpkg-divert --truename /usr/bin/caddy)" = /usr/bin/caddy.deb ] &&
        [ -x /usr/bin/caddy.deb ]
}
# url NAME[:PORT] [PATH] prints the address of NAME in the host's zone.
url() {
    local name=${1%%:*}
    echo "https://$name.$zone${1#"$name"}/${2:-}"
}
# status NAME[:PORT] [PATH] prints the HTTP status of NAME's PATH, under staging's roots alone. It
# asks Caddy's own port for each, as the table of ports takes no packet of the host's. An error of
# TLS or of the connection prints 000.
status() {
    curl --silent --output /dev/null --write-out '%{http_code}' --max-time 10 \
        --connect-to "::$at:443" --cacert "$roots" "$(url "$@")" || true
}
# gives CODE NAME[:PORT] [PATH] holds where NAME's PATH answers CODE. Where it does not, it prints
# the journal's end.
gives() {
    local got
    got=$(status "${@:2}")
    [ "$got" = "$1" ] && return
    echo "$(url "${@:2}") gave $got, not $1"
    journalctl --unit caddy.service --no-pager --lines 20 || true
    return 1
}
# serving starts a page server on main's port 8080, on every address, and waits for it.
serving() {
    incus exec main -- systemd-run --unit=ci-http --working-directory=/tmp python3 -m http.server 8080 &&
        waits 30 incus exec main -- curl --silent --output /dev/null --max-time 2 http://127.0.0.1:8080/
}
# certificate holds where Caddy serves staging's certificate of the zone. Caddy asks for it as the
# second setup starts it, and the record takes a minute or two to reach the zone's nameservers. Two
# runs at once each write a record of their own.
certificate() {
    local check=(/usr/local/bin/ws ubuntu host caddy check) issuer
    waits 300 "${check[@]}" >/dev/null 2>&1 || {
        "${check[@]}" || true
        journalctl --unit caddy.service --no-pager --lines 60 || true
        return 1
    }
    issuer=$(openssl s_client -connect "$at:443" -servername "www.$zone" </dev/null 2>/dev/null | openssl x509 -noout -issuer)
    echo "$issuer"
    grep -qF '(STAGING)' <<<"$issuer"
}
# token_kept_out holds where journald drops the line by which Caddy prints a malformed token, and
# neither Caddy's environment nor its files hold the one it runs with.
token_kept_out() {
    local token=/run/credentials/caddy.service/ws-dns-token
    [ -s "$token" ] && systemctl show --value -p LogFilterPatterns caddy.service | grep -qF 'API token .* appears invalid' &&
        [ "$(journalctl --unit caddy.service --no-pager -o cat | grep -cF -f "$token")" = 0 ] &&
        ! grep -qF -f "$token" "/proc/$(systemctl show -P MainPID caddy.service)/environ" &&
        ! grep -rqF -f "$token" /etc/caddy /var/lib/caddy
}
# no_record holds where the runner has no tailnet address, so that Caddy's module looked for one in
# vain and wrote no record to the domain's real zone.
no_record() {
    local log
    [ -z "$(ip -4 -o addr show dev tailscale0 2>/dev/null)" ] || return 1
    log=$(journalctl --unit caddy.service --no-pager -o cat)
    grep -qF 'initial IP lookup failed' <<<"$log" && ! grep -qF 'updating DNS record' <<<"$log"
}
page() { [ "$(status main:8080)" = 200 ]; }
first_page() { waits 30 page || gives 200 main:8080; }
# SigNoz's route passes its name to the UI's port, which serves SigNoz's API too.
readyz=api/v2/readyz
ui() { [ "$(status signoz $readyz)" = 200 ]; }
ui_ready() { waits 60 ui || gives 200 signoz $readyz; }
# asked SITE MODE DEST prints the status of SigNoz's readyz to a request as a browser sends it.
# Its Sec-Fetch headers say that a page of SITE asked in MODE for DEST.
asked() {
    curl --silent --output /dev/null --write-out '%{http_code}' --max-time 10 --header "Sec-Fetch-Site: $1" \
        --header "Sec-Fetch-Mode: $2" --header "Sec-Fetch-Dest: $3" --resolve "signoz.$zone:443:$at" \
        --cacert "$roots" "https://signoz.$zone/$readyz" || true
}
# foreign_refused holds where Caddy refuses another site's fetch of SigNoz's API, and passes a
# link's page load and the UI's own fetch.
foreign_refused() {
    [ "$(asked same-site cors empty)" = 403 ] && [ "$(asked cross-site no-cors empty)" = 403 ] &&
        [ "$(asked cross-site navigate document)" = 200 ] && [ "$(asked same-origin cors empty)" = 200 ]
}
# listens holds where Caddy listens on every address's 443 alone, and no UDP.
listens() {
    [ "$(ss -Hlntp | awk '/"caddy"/ { print $4 }' | LC_ALL=C sort | tr '\n' ' ')" = "*:443 " ] &&
        ! ss -Hlnup | grep -qF '"caddy"'
}
# admin_kept holds where the admin API answers root on its socket, and no other user than Caddy's.
admin_kept() {
    local ask=(curl --silent --output /dev/null --max-time 5 --unix-socket /run/caddy/admin.sock http://localhost/config/)
    "${ask[@]}" && ! runuser -u nobody -- "${ask[@]}"
}
# https_rule holds where one rule of ufw names port 443, and lets it in on tailscale0 alone.
https_rule() {
    local rules
    rules=$(ufw show added | grep -E '(^ufw allow| port) 443([ /]|$)') || return 1
    [ "$(wc -l <<<"$rules")" = 1 ] && grep -qF "ufw allow in on tailscale0 to any port 443 proto tcp " <<<"$rules"
}
# main_refused holds where the host opens TCP 443 at the bridge address, and main does not. A TLS
# probe would fail at Caddy's handshake too, as a URL of an address sends no name.
main_refused() {
    local open="exec 3<>/dev/tcp/$bridge/443"
    timeout 5 bash -c "$open" && incus exec main -- true && ! incus exec main -- timeout 5 bash -c "$open"
}
# main_no_ui holds where main's request for SigNoz's UI by its name, with no check of the
# certificate, gets no answer.
main_no_ui() {
    incus exec main -- true && ! incus exec main -- curl --silent --insecure --output /dev/null --max-time 5 \
        --resolve "signoz.$zone:443:$bridge" "https://signoz.$zone/$readyz"
}
# table_loaded holds where the role's table is in force for the tailnet's link, and its unit enabled.
table_loaded() {
    [ "$(systemctl is-enabled ws-caddy-ports.service)" = enabled ] &&
        nft list table ip ws_caddy | grep -qE 'iifname "tailscale0" .* dport 1024-65535 redirect to :443$'
}
# plug makes the device's link, and lets HTTPS in on it as ufw does on tailscale0.
plug() {
    ip netns add ws-dev && ip link add "$link" type veth peer name ws-ci1 &&
        ip link set ws-ci1 netns ws-dev && ip addr add "$link_at/30" dev "$link" && ip link set "$link" up &&
        ip netns exec ws-dev ip addr add 192.0.2.2/30 dev ws-ci1 && ip netns exec ws-dev ip link set ws-ci1 up &&
        ufw "${link_rule[@]}"
}
# device CODE PORT holds where the device gets CODE from https://main.ZONE:PORT at the host's end of
# the link. 000 is no answer.
device() {
    local got
    got=$(ip netns exec ws-dev curl --silent --output /dev/null --write-out '%{http_code}' --max-time 5 \
        --resolve "main.$zone:$2:$link_at" --cacert "$roots" "$(url "main:$2")") || true
    [ "$got" = "$1" ] || { echo "$(url "main:$2") gave the device $got, not $1" && return 1; }
}
# closed holds where the device reaches Caddy on 443, which names no port of main's, and not on 8080.
closed() { waits 10 device 404 443 && device 000 8080; }
# load_ports loads the role's own file for the device's link, as a second table.
load_ports() {
    sed -e "s/tailscale0/$link/g" -e 's/ws_caddy/ws_caddy_ci/g' /usr/local/lib/ws/caddy/ports.nft | nft -f - &&
        nft list table ip ws_caddy_ci | grep -qF "iifname \"$link\""
}
# edges holds where the host keeps port 1023, and Caddy takes 1024 and the last one, where main has
# no service.
edges() { device 000 1023 && device 502 1024 && device 502 65535; }
# published holds where Caddy takes a port that a container of the host publishes on every address.
published() {
    docker run --detach --rm --name ws-ci-published --publish 0.0.0.0:18082:80 "$image" sleep 300 &&
        docker port ws-ci-published | grep -qF 0.0.0.0:18082 && device 502 18082
}

must "caddy is ws's build, with its DNS modules, beside the package's" built
must "the second setup started Caddy, which the boot starts too" \
    bash -c "systemctl is-active --quiet caddy.service && systemctl is-enabled --quiet caddy.service"
must "Caddy gets the certificate of the host's zone from Let's Encrypt's staging" certificate
must "Caddy's journal, environment and files hold no DNS token" token_kept_out
must "Caddy writes no public record, as the runner holds no tailnet address" no_record
must "main serves a page on its port 8080" serving
must "Caddy passes main.HOST.DOMAIN:8080 to main's port 8080, under staging's root" first_page
must "a port of main's where nothing listens gives 502" gives 502 main:8081
must "a name of no guest gives 502" gives 502 noguest:8080
must "a guest's name with no port gives 404" gives 404 main
must "Caddy passes signoz.HOST.DOMAIN to SigNoz's UI, under staging's root" ui_ready
must "Caddy refuses another site's page a request to SigNoz's UI" foreign_refused
must "Caddy listens on TCP 443 of every address alone" listens
must "Caddy's admin API answers on its socket, and no user but Caddy's and root" admin_kept
must "ufw lets HTTPS in from the tailnet alone" https_rule
must "main does not reach Caddy" main_refused
must "main does not reach SigNoz's UI by its name" main_no_ui
must "the table of the tailnet's ports from 1024 up is in force, and its unit enabled" table_loaded
must "a device's link to the host stands" plug
must "a device opens no port of main's without the table of ports" closed
must "the table of ports loads for the device's link" load_ports
must "a device opens main.HOST.DOMAIN:8080 as main's page" device 200 8080
must "a port below 1024 stays the host's, and the last one is Caddy's" edges
must "a port that a container of the host publishes takes no request of a device's" published
