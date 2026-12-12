#!/bin/bash
# Check 34 of ubuntu/checks/README.md, as root on a host from the installer's LVM layout. It reads
# root and ws-pool in root's group, the pool on ws-pool, ZFS's ashift and SigNoz's image. It prints
# a line a check, ok or FAIL, then the sizes to record, and exits 1 where any fails. It changes
# nothing.
set -uo pipefail

fails=0
gib=$((1 << 30))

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

# budget prints B of a drive of $1 bytes: an eighth of it, up to 256 GiB, down to a whole GiB.
budget() {
    local b=$(($1 / 8))
    [ "$b" -le $((256 * gib)) ] || b=$((256 * gib))
    echo $((b / gib * gib))
}

# at_least succeeds where the number $2 is $3 or more, else names $1.
at_least() {
    [ "$2" -ge "$3" ] || {
        echo "$1 is $2, under $3"
        return 1
    }
}

# equals succeeds where $2 and $3 are the same, else names $1.
equals() {
    [ "$2" = "$3" ] || {
        echo "$1 is $2, not $3"
        return 1
    }
}

main() {
    local number group lv size drives count drive b pool ashift image floor
    number=$(mountpoint -d /)
    read -r group lv size < <(lvs --noheadings --units b --nosuffix -o vg_name,lv_name,lv_size,lv_kernel_major,lv_kernel_minor |
        awk -v n="$number" '$4 ":" $5 == n { print $1, $2, $3 }')
    [ -n "${group:-}" ] || {
        fail "34 root is an LVM volume" "lvs lists no volume of root's device $number"
        return 1
    }
    pass "34 root is the LVM volume $group/$lv"
    # lsblk's inverse tree gives a row for each parent, so a disk may come twice: each counts once.
    drives=$(lsblk -nbr -s -o NAME,SIZE,TYPE "/dev/$group/$lv" | awk '$3 == "disk" && !seen[$1]++ { print $2 }')
    count=$(grep -c . <<<"$drives")
    [ "$count" -eq 1 ] || {
        fail "34 root's volume sits on one drive" "lsblk gives $count drives under /dev/$group/$lv"
        return 1
    }
    pass "34 root's volume sits on one drive"
    drive=$drives
    b=$(budget "${drive:-0}")
    check "34 root's volume is 2B or more" at_least "root's volume" "$size" $((2 * b))
    pool=$(lvs --noheadings --units b --nosuffix -o lv_size "$group/ws-pool" 2>/dev/null | tr -d ' ')
    check "34 ws-pool is in $group" equals "ws-pool's size" "${pool:+found}" found
    check "34 Incus's pool sits on ws-pool" equals "the pool's device" \
        "$(incus storage get ws volatile.initial_source)" "/dev/$group/ws-pool"
    ashift=$(zdb -l "/dev/$group/ws-pool" | awk '$1 == "ashift:" { print $2; exit }')
    check "34 the pool's vdev takes ashift 12 or more" at_least "the vdev's ashift" "${ashift:-0}" 12
    floor=$(cat /sys/module/zfs/parameters/zfs_vdev_min_auto_ashift)
    check "34 the module's ashift floor is 12 or more" at_least "zfs_vdev_min_auto_ashift" "${floor:-0}" 12
    image=$(stat -c %s /var/lib/ws/signoz/clickhouse.img)
    check "34 SigNoz's image is B" equals "the image's size" "${image:-0}" "$b"
    printf 'Record: drive %s, B %s, root %s, ws-pool %s, image %s bytes; ashift %s\n' \
        "${drive:-?}" "$b" "$size" "${pool:-?}" "${image:-?}" "${ashift:-?}"
    [ "$fails" -eq 0 ]
}

[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
