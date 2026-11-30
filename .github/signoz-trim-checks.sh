#!/bin/bash
# The host job's check that ws's trim keeps SigNoz's telemetry under its cap, oldest days first. It
# runs on the host as root after setup. It inserts a log three days old, asks the trim for a cap of
# one byte, and reads from ClickHouse that the past days go and today's stay.
# ubuntu/roles/signoz/README.md#the-storage-cap
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

trim=(/usr/local/bin/ws ubuntu host signoz trim)
query() { docker exec signoz-telemetrystore-clickhouse-0-0 clickhouse-client --query "$1"; }

# parts WHERE counts the active partitions of traces, logs and metrics whose day passes WHERE. A
# partition's day is the date that its key starts with.
parts() {
    query "SELECT count() FROM system.parts WHERE active
        AND database IN ('signoz_traces', 'signoz_logs', 'signoz_metrics')
        AND toDateOrNull(extract(partition, '[0-9]{4}-[0-9]{2}-[0-9]{2}')) $1"
}

# The probe's log is three days old, in a partition of its own day.
query "INSERT INTO signoz_logs.logs_v2 (ts_bucket_start, timestamp, body)
    SELECT intDiv(toUnixTimestamp(now() - INTERVAL 3 DAY), 1800) * 1800,
        toUnixTimestamp64Nano(now64(9) - INTERVAL 3 DAY), 'ws trim probe'"
probe_held() { [ "$(parts '= today() - 3')" -gt 0 ]; }
must "an active partition of the probe's day holds it" probe_held

# A cap of one byte is under any day. --cap-bytes puts it in place of the values' caps.
check_finds_days() { ! "${trim[@]}" --check --cap-bytes 1 2>/dev/null; }
must "a check with a cap of one byte finds the days due" check_finds_days
must "the check dropped nothing" probe_held

trim_fails() { ! "${trim[@]}" --cap-bytes 1 2>/dev/null; }
must "the trim fails where today's data alone passes the cap" trim_fails
# The check asks for the probe's day alone, as the collector may write a past day again at any
# time. A week's series go under the day that the week starts on.
probe_gone() { [ "$(parts '= today() - 3')" -eq 0 ]; }
must "the probe's day is gone" probe_gone
today_stays() { [ "$(parts '= today()')" -gt 0 ]; }
must "today's partitions stay" today_stays

must "a check with the values' cap finds nothing due" "${trim[@]}" --check
must "the timer runs" systemctl is-active --quiet ws-signoz-trim.timer
