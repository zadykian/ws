#!/bin/bash
# The host job's check that the collectors mask a token's shape on its way to the host's SigNoz, a
# guest's and the host's own. It runs on the host as root after setup, with the guest's name as $1.
# From each side, it sends a span and logs with made-up GitHub tokens to the collector's OTLP/HTTP
# port, and journal lines, one with a colour's escape. It then reads each from the host's ClickHouse.
# ubuntu/roles/otelcol/README.md#the-tokens-shapes
set -euo pipefail

guest=$1

mark=ws-redact-$(cut -c 1-8 /proc/sys/kernel/random/uuid)
# Made up at run time, of the shapes alone, so that no file holds one: a personal token, a user's
# and a refresh token of 76 characters.
hex() { tr -d - </proc/sys/kernel/random/uuid; }
token=ghp_$(hex)abcd
user=ghu_$(hex)abcd
refresh=ghr_$(hex)$(hex)abcdefghijkl
now=$(date +%s%N)

# on WHERE COMMAND... runs the command on the host, or in the guest WHERE.
on() {
    local where=$1
    shift
    if [ "$where" = host ]; then "$@"; else incus exec "$where" -- "$@"; fi
}

post() {
    on "$1" curl --silent --show-error --fail --max-time 10 -H 'Content-Type: application/json' \
        --data-binary @- "http://127.0.0.1:4318/v1/$2"
}

# send WHERE sends each from that side. The logs name the host as their source, which a guest's
# must not keep, and one holds the token inside a list.
send() {
    local m=$mark-$1
    post "$1" logs >/dev/null <<EOF
{"resourceLogs":[{"resource":{"attributes":[{"key":"ws.source","value":{"stringValue":"host"}}]},
 "scopeLogs":[{"logRecords":[{"timeUnixNano":"$now","body":{"stringValue":"$m-log $token"}},
 {"timeUnixNano":"$now","body":{"stringValue":"$m-shapes $user $refresh"}},
 {"timeUnixNano":"$now","body":{"stringValue":"$m-list"},"attributes":[{"key":"ws.list",
  "value":{"arrayValue":{"values":[{"stringValue":"token $token"}]}}}]}]}]}]}
EOF
    post "$1" traces >/dev/null <<EOF
{"resourceSpans":[{"scopeSpans":[{"spans":[{"traceId":"$(hex)","spanId":"$(hex | cut -c 1-16)",
 "name":"$m-span","kind":1,"startTimeUnixNano":"$now","endTimeUnixNano":"$((now + 1000000))",
 "attributes":[{"key":"ws.check","value":{"stringValue":"token $token"}}]}]}]}]}
EOF
    on "$1" logger -p user.info -t ws-redact "$m-journal $token"
    # journalctl gives a line with a non-printable byte as numbers, which the receiver makes text.
    printf '%s-escape \033[1m%s\033[0m\n' "$m" "$token" | on "$1" systemd-cat -t ws-redact -p info
}

query() { docker exec signoz-telemetrystore-clickhouse-0-0 clickhouse-client --query "$1" 2>&1; }

# stored waits up to a minute for ClickHouse to answer the query $2 with $3, and names the case $1.
stored() {
    local got
    for _ in $(seq 12); do
        got=$(query "$2")
        [ "$got" = "$3" ] && return 0
        sleep 5
    done
    echo "::error::$1: SigNoz answered '$got', want '$3'"
    return 1
}

logs=signoz_logs.distributed_logs_v2
spans=signoz_traces.distributed_signoz_index_v3

# masked WHERE SOURCE reads what that side sent back from ClickHouse, each with **** in place of a
# token. SOURCE is the ws.source that its logs hold there.
masked() {
    local m=$mark-$1
    stored "$1's log" "SELECT body FROM $logs WHERE body LIKE '$m-log %'" "$m-log ****"
    stored "$1's user and refresh tokens" "SELECT body FROM $logs WHERE body LIKE '$m-shapes %'" "$m-shapes **** ****"
    stored "$1's list" "SELECT position(attributes_string['ws.list'], '****') > 0 FROM $logs WHERE body = '$m-list'" 1
    stored "$1's source" "SELECT resources_string['ws.source'] FROM $logs WHERE body = '$m-list'" "$2"
    stored "$1's journal line" "SELECT body FROM $logs WHERE body LIKE '$m-journal %'" "$m-journal ****"
    stored "$1's line with an escape" "SELECT position(body, '****') > 0 FROM $logs WHERE startsWith(body, '$m-escape ')" 1
    stored "$1's span" "SELECT attributes_string['ws.check'] FROM $spans WHERE name = '$m-span'" "token ****"
}

send "$guest"
send host
masked "$guest" guest
masked host host
# No token reached SigNoz in a body or an attribute either.
for t in "$token" "$user" "$refresh"; do
    has="arrayExists(v -> position(v, '$t') > 0, mapValues(attributes_string))"
    stored "a token anywhere" "SELECT (SELECT count() FROM $logs WHERE position(body, '$t') > 0 OR $has) +
        (SELECT count() FROM $spans WHERE $has)" 0
done
echo "ok: a token in a span, a log, a list and a journal line reaches SigNoz masked, from $guest and the host"
