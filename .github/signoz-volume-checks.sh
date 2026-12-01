#!/bin/bash
# The host job's check of ClickHouse's volume. It shows where the data sits, and that the volume
# grows under a running ClickHouse and refuses a lower size. It shows that a full volume stops
# the inserts alone. It runs on the host as root after setup, and leaves the volume and the values
# at 3 GiB, as a volume never shrinks.
# ubuntu/roles/signoz/README.md#the-volume
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

mount=/var/lib/ws/signoz/clickhouse
image=/var/lib/ws/signoz/clickhouse.img
values=/etc/ws/values.yml
container=signoz-telemetrystore-clickhouse-0-0
volume=(/usr/local/bin/ws ubuntu host signoz volume)
query() { docker exec "$container" clickhouse-client --query "$1"; }

# The runner's root is a disk of its own size, which the log of a run does not show otherwise.
df -h /

# says TEXT COMMAND... holds where COMMAND fails and prints TEXT, and shows what it printed
# otherwise. A command that fails for another reason proves nothing.
says() {
    local text=$1 out
    shift
    if out=$("$@" 2>&1) || ! grep -qF -- "$text" <<<"$out"; then
        echo "$out" >&2
        return 1
    fi
}

# fs_bytes is the size of the ext4 that statfs shows, which is the file's less the fs's own blocks.
fs_bytes() { echo $(($(stat -f -c '%b' "$mount") * $(stat -f -c '%S' "$mount"))); }
avail_bytes() { echo $(($(stat -f -c '%a' "$1") * $(stat -f -c '%S' "$1"))); }

# Case 1: the data sits on the volume.
on_loop() { [ "$(findmnt -n -o SOURCE,FSTYPE --mountpoint "$mount" | sed -E 's|^/dev/loop[0-9]+ |loop |')" = 'loop ext4' ]; }
must "the volume is an ext4 on a loop device at its mount point" on_loop
bound() {
    [ "$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/var/lib/clickhouse"}}{{.Type}} {{.Source}}{{end}}{{end}}' "$container")" \
        = "bind $mount/data" ]
}
must "ClickHouse's data is a bind of the volume's data directory" bound
must "the data directory is ClickHouse's own" test "$(stat -c %u:%g "$mount/data")" = 101:101
# ext4 may still zero a short tail of an extent by a zero-out, so a thousandth of the size is
# allowed.
held() {
    local used size
    used=$(du -B1 "$image" | cut -f1)
    size=$(stat -c %s "$image")
    [ "$used" -ge "$((size - size / 1000))" ] || {
        echo "the image holds $used bytes of $size" >&2
        return 1
    }
}
must "the image holds every block of its size" held
# The disk's free space is the ext4's less the floor of 256 MiB, within what ClickHouse writes
# between the two readings.
floor_took() {
    local free
    free=$(query "SELECT toString(free_space) FROM system.disks WHERE name = 'default'")
    [ "$((free + 268435456 - $(avail_bytes "$mount")))" -lt 67108864 ] &&
        [ "$((free + 268435456 - $(avail_bytes "$mount")))" -gt -67108864 ]
}
must "ClickHouse's disk keeps 256 MiB free" floor_took

# Case 2: the volume grows under a running ClickHouse, and refuses a lower size.
cap() { sed -i "s/^WS_SIGNOZ_STORAGE_CAP_GIB: .*/WS_SIGNOZ_STORAGE_CAP_GIB: $1/" "$values"; }
grown() { [ "$(fs_bytes)" -gt 2684354560 ] && [ "$(fs_bytes)" -le 3221225472 ]; }
running() { [ "$(docker inspect -f '{{.State.Running}}' "$container")" = true ]; }
cap 3
must "the volume takes the larger size" "${volume[@]}"
must "the ext4 grew to the larger size" grown
must "ClickHouse runs through the growth" running
must "the grown image holds every block of its size" held
must "a check finds the volume as wanted" "${volume[@]}" --check
cap 2
must "a lower size is refused, with the runbook named" says runbook "${volume[@]}" --check
cap 3
must "the larger size is wanted again" "${volume[@]}" --check

# Case 3: a full volume stops the inserts alone. The timer's trim would meet the filler, fail its
# unit and may drop the probe, so the timer stops for the case and starts after it.
filler=$mount/filler
systemctl stop ws-signoz-trim.timer ws-signoz-trim.service
trap 'rm -f "$filler"; systemctl start ws-signoz-trim.timer' EXIT
insert() {
    query "INSERT INTO signoz_logs.logs_v2 (ts_bucket_start, timestamp, body)
        SELECT intDiv(toUnixTimestamp(now() - INTERVAL 3 DAY), 1800) * 1800,
            toUnixTimestamp64Nano(now64(9) - INTERVAL 3 DAY), 'ws volume probe'"
}
drop_probe() {
    local id
    id=$(query "SELECT toString(any(partition_id)) FROM system.parts WHERE active
        AND database = 'signoz_logs' AND table = 'logs_v2'
        AND toDateOrNull(extract(partition, '[0-9]{4}-[0-9]{2}-[0-9]{2}')) = today() - 3")
    query "ALTER TABLE signoz_logs.logs_v2 DROP PARTITION ID '$id'"
}
must "an insert succeeds on a volume with room" insert
root_before=$(avail_bytes /)
# The filler leaves 128 MiB, under the floor, at the volume's root and not in data.
fallocate -l "$(($(avail_bytes "$mount") - 134217728))" "$filler"
must "an insert fails on a full volume with no space" says NOT_ENOUGH_SPACE insert
root_kept() { [ "$((root_before - $(avail_bytes /)))" -lt 67108864 ]; }
must "the root's free space did not go to the filler" root_kept
must "a drop of the probe's partition succeeds on a full volume" drop_probe
rm -f "$filler"
must "an insert succeeds again once the filler goes" insert
must "the probe's partition drops again" drop_probe
