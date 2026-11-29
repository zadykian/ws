#!/bin/bash
# The host job's check that a guest's collector masks a token's shape on its way to the host's
# SigNoz. It runs on the host as root after setup, with the guest's name as $1. In the guest, it sends a
# span and a log with a made-up GitHub token to the collector's OTLP/HTTP port, and a journal line
# by logger. It then reads each from the host's ClickHouse.
# ubuntu/roles/otelcol/README.md#the-tokens-shapes
set -euo pipefail

guest=$1

mark=ws-redact-$(cut -c 1-8 /proc/sys/kernel/random/uuid)
# Made up at run time, of the shape alone, so that no file holds one.
token=ghp_$(tr -d - </proc/sys/kernel/random/uuid | cut -c 1-32)abcd
now=$(date +%s%N)

post() {
    incus exec "$guest" -- curl --silent --show-error --fail --max-time 10 -H 'Content-Type: application/json' \
        --data-binary @- "http://127.0.0.1:4318/v1/$1"
}

post logs >/dev/null <<EOF
{"resourceLogs":[{"scopeLogs":[{"logRecords":[{"timeUnixNano":"$now",
 "body":{"stringValue":"$mark-log $token"}}]}]}]}
EOF
post traces >/dev/null <<EOF
{"resourceSpans":[{"scopeSpans":[{"spans":[{"traceId":"$(tr -d - </proc/sys/kernel/random/uuid)",
 "spanId":"$(tr -d - </proc/sys/kernel/random/uuid | cut -c 1-16)","name":"$mark-span","kind":1,
 "startTimeUnixNano":"$now","endTimeUnixNano":"$((now + 1000000))",
 "attributes":[{"key":"ws.check","value":{"stringValue":"token $token"}}]}]}]}]}
EOF
incus exec "$guest" -- logger -p user.info -t ws-redact "$mark-journal $token"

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
stored "the log" "SELECT body FROM $logs WHERE body LIKE '$mark-log %'" "$mark-log ****"
stored "the journal line" "SELECT body FROM $logs WHERE body LIKE '$mark-journal %'" "$mark-journal ****"
stored "the span" "SELECT attributes_string['ws.check'] FROM $spans WHERE name = '$mark-span'" "token ****"
# The token reached SigNoz in no body and no attribute either.
has="arrayExists(v -> position(v, '$token') > 0, mapValues(attributes_string))"
stored "the token anywhere" "SELECT (SELECT count() FROM $logs WHERE position(body, '$token') > 0 OR $has) +
    (SELECT count() FROM $spans WHERE $has)" 0
echo "ok: a token in a span, a log and a journal line reaches SigNoz masked"
