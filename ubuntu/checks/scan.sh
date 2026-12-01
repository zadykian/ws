#!/bin/bash
# Seeks the values on standard input, one a line, in a guest, as root there: in its files, its
# processes' environments and command lines, and its journal. host-secrets.sh pushes it into each guest
# for check 15, and CI's host job runs it in ci (ubuntu/checks/README.md). Run as
#
#   scan.sh [SINCE] <VALUES
#
# SINCE, a Unix time, bounds the seek to the files changed and the journal written since then, as
# no copy is older than its value. Without it, it reads each file under 1 GiB. Its mark, in a file
# it plants, in its grep's environment and in a journal line, shows that each reader sees a value.
# It prints the places alone, never a value, and exits 1 where it finds one or misses its mark.
set -uo pipefail

roots=(/ /dev/shm)
proc=/proc
plant=/var/tmp

# patterns prints grep's patterns, the values and the mark, to a pipe alone: no file holds a value.
patterns() { printf '%s\n' "$values" "$mark"; }

# seek prints the path, a NUL and the match a line, for each pattern in the files. A batch where a
# file's name holds a value prints a line of its own.
seek() {
    grep -aHZoFs -f <(patterns) -- "$@"
    if printf '%s\n' "$@" | grep -qF -f <(printf '%s\n' "$values"); then
        printf '%s\0name\n' "a file's name"
    fi
}

# files seeks in the regular files under the roots, a thousand a grep, as the arguments have a cap.
files() {
    local newer=() batch=() path
    [ -z "$since" ] || newer=(-newerct "@$since")
    while IFS= read -r -d '' path; do
        batch+=("$path")
        [ "${#batch[@]}" -lt 1000 ] || {
            seek "${batch[@]}"
            batch=()
        }
    done < <(find "${roots[@]}" \( -path "$proc" -o -path /sys -o -path /dev \) -prune -o \
        -type f -size -1024M "${newer[@]}" -print0 2>/dev/null)
    [ "${#batch[@]}" -eq 0 ] || seek "${batch[@]}"
}

# environs seeks in each process's environment and command line. The mark in its grep's own
# environment shows that it reads one.
environs() {
    WS_SCAN_MARK=$mark bash -c 'exec grep -aHZoFs -f "$1" -- "$2"/[0-9]*/environ "$2"/[0-9]*/cmdline' \
        _ <(patterns) "$proc"
}

# journal seeks in the journal's export, which holds each field whole, compressed or not.
journal() {
    local from=()
    [ -z "$since" ] || from=(--since "@$since")
    journalctl "${from[@]}" -o export --no-pager 2>/dev/null | grep -aHZoFs --label=journal -f <(patterns)
}

# report prints a line a match, a control for the mark and a value's place for the rest. A place
# whose name holds a value is not printed.
report() {
    local path match
    while IFS= read -r -d '' path && IFS= read -r match; do
        if printf '%s\n' "$path" | grep -qF -f <(printf '%s\n' "$values"); then
            path="a place whose name holds one"
        fi
        if [ "$match" = "$mark" ]; then echo "control: $path"; else echo "value: $path"; fi
    done
}

# verdict fails where a value was seen, or where a reader missed the mark.
verdict() {
    local missed=() found
    grep -qxF "control: $planted" <<<"$seen" || missed+=(files)
    grep -qE '^control: .*/environ$' <<<"$seen" || missed+=(environments)
    grep -qxF 'control: journal' <<<"$seen" || missed+=(journal)
    found=$(grep -c '^value: ' <<<"$seen")
    if [ "$found" -gt 0 ] || [ "${#missed[@]}" -gt 0 ]; then
        echo "FAIL a value in $found place(s), and the mark missed in: ${missed[*]:-none}"
        return 1
    fi
    echo "ok   no value in the files, the environments or the journal, and the mark seen in each"
}

main() {
    since=${1:-}
    values=$(grep -v '^$')
    [ -n "$values" ] || {
        echo "FAIL no value came on standard input"
        return 1
    }
    mark=ws-scan-$(tr -d - </proc/sys/kernel/random/uuid | cut -c 1-16)
    planted=$(mktemp "$plant/ws-scan.XXXXXX") || return 1
    trap 'rm -f -- "$planted"' EXIT
    printf '%s\n' "$mark" >"$planted"
    logger -t ws-scan "$mark"
    journalctl --sync
    seen=$({
        files
        environs
        journal
    } | report | sort -u)
    [ -z "$seen" ] || printf '%s\n' "$seen"
    verdict
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
