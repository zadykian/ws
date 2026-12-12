#!/bin/bash
# Check 35 of ubuntu/checks/README.md: the host's services keep up under a guest's load, as root on
# the host. Run as
#
#   pressure.sh GUEST [PART...]
#
# PART is weights, latency or oom, and without one it runs each. latency loads each CPU of GUEST,
# then of system.slice too, for a while, and oom fills GUEST's memory till the kernel ends the
# filler. It prints a line a check, ok or FAIL, and the lines to record, and exits 1 where any
# fails.
set -uo pipefail

fails=0
ws=/usr/local/bin/ws
cgroup=${CGROUP_ROOT:-/sys/fs/cgroup}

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

# share succeeds where LOW, memory.low in bytes, is the Nth part of MEMTOTAL, /proc/meminfo's kB,
# within a MiB, as the kernel keeps whole pages.
share() {
    local low=$1 want=$(($2 * 1024 / $3))
    local off=$((low - want))
    [ "${off#-}" -le 1048576 ] || {
        echo "memory.low is $low bytes, want 1/$3 of the RAM, $want"
        return 1
    }
}

# recursive succeeds where the cgroup2 mount's OPTIONS hold memory_recursiveprot, without which
# the slice's memory.low protects nothing under it.
recursive() {
    tr , '\n' <<<"$1" | grep -qx memory_recursiveprot || {
        echo "cgroup2 is mounted with $1, no memory_recursiveprot"
        return 1
    }
}

# kept succeeds where the time LOADED, in ms, is at most twice IDLE and a second.
kept() {
    [ "$2" -le $(($1 * 2 + 1000)) ] || {
        echo "took ${2}ms under load, ${1}ms idle"
        return 1
    }
}

# took prints the milliseconds that the command takes, and fails where it does.
took() {
    local start end
    start=$(date +%s%N)
    "$@" >/dev/null 2>&1 || return 1
    end=$(date +%s%N)
    echo $(((end - start) / 1000000))
}

# lost prints the lines of BEFORE that AFTER lacks: a daemon that died, or that runs at a new PID.
# A line of AFTER's alone is an instance of a guest's socket that started meanwhile.
lost() {
    comm -23 <(sort <<<"$1") <(sort <<<"$2")
}

# scored succeeds where each NAME=PID line of LINES names a process at the score -500, read from
# PROC_ROOT, /proc where unset.
scored() {
    local name pid score
    while IFS='=' read -r name pid; do
        score=$(cat "${PROC_ROOT:-/proc}/$pid/oom_score_adj" 2>/dev/null) || {
            echo "$name has no process $pid"
            return 1
        }
        [ "$score" = -500 ] || {
            echo "$name holds the OOM score $score, want -500"
            return 1
        }
    done <<<"$1"
}

# outweighs succeeds where HOST, the CPU time of system.slice's load in µs, is three times GUEST's
# or more. Their weights 1000 and 100 give ten times, and no drop-in would give it once.
outweighs() {
    [ "$1" -ge $(($2 * 3)) ] || {
        echo "the host's load took ${1}µs of CPU and the guest's ${2}µs, want three times or more"
        return 1
    }
}

# usage prints the CPU time, in µs, of the cgroup at the path.
usage() {
    awk '$1 == "usage_usec" { print $2; found = 1 } END { exit !found }' "$1/cpu.stat" 2>/dev/null
}

# daemons prints UNIT=MAINPID for tailscaled, dockerd, the collector and acng, and for charon and
# each of ws's daemons that runs. Then it prints CONTAINER=PID for each of SigNoz's that runs.
daemons() {
    local u units
    units=$(systemctl list-units --type=service --state=running --no-legend --plain 'ws-*' strongswan.service |
        awk '{ print $1 }')
    for u in tailscaled.service docker.service otelcol-contrib.service apt-cacher-ng.service $units; do
        printf '%s=%s\n' "$u" "$(systemctl show -p MainPID --value "$u")"
    done
    docker ps -q --filter label=com.docker.compose.project=signoz |
        xargs -r docker inspect -f '{{.Name}}={{.State.Pid}}' | sort
}

weights() {
    local total slice part
    total=$(awk '/^MemTotal:/ { print $2 }' /proc/meminfo)
    for slice in system.slice:8 docker.slice:16; do
        part=${slice#*:} slice=${slice%:*}
        check "35 $slice weighs 1000" grep -qx 1000 "$cgroup/$slice/cpu.weight"
        check "35 $slice keeps 1/$part of the RAM" share "$(cat "$cgroup/$slice/memory.low")" "$total" "$part"
    done
    check "35 the slices' memory.low reaches their services" recursive "$(findmnt -no OPTIONS "$cgroup")"
}

# The probes of the host's services: SigNoz's UI, and the guests' list, which asks Incus.
probe_signoz() { curl -fsS -o /dev/null http://127.0.0.1:3301; }
probe_guests() { "$ws" ubuntu host guests list; }

latency() {
    local g=$1 name loaded load
    local -A idle
    for name in signoz guests; do
        idle[$name]=$(took "probe_$name") || fail "35 $name answers idle" "the probe failed"
    done
    # shellcheck disable=SC2016 # the guest's sh expands them
    incus exec "$g" -- sh -c 'for i in $(seq "$(nproc)"); do yes ws-pressure >/dev/null & done; wait' &
    load=$!
    sleep 10
    for name in signoz guests; do
        if ! loaded=$(took "probe_$name"); then
            fail "35 $name answers under $g's load" "the probe failed"
        elif [ -n "${idle[$name]:-}" ]; then
            check "35 $name keeps up under $g's load" kept "${idle[$name]}" "$loaded"
            echo "Record: $name ${idle[$name]}ms idle, ${loaded}ms under load"
        fi
    done
    contend "$g"
    incus exec "$g" -- pkill -xf 'yes ws-pressure'
    wait "$load" 2>/dev/null
}

# contend loads system.slice as GUEST is loaded, by a transient unit of a yes a CPU, and compares
# the two cgroups' CPU time over ten seconds. The probes alone would pass at any weight, as each
# asks for less than a CPU.
contend() {
    local g=$1 unit=pressure-load.service h0 g0 h1 g1
    local host=$cgroup/system.slice/$unit guest=$cgroup/lxc.payload.$g
    # RuntimeMaxSec= ends the load where the script dies before it stops the unit.
    # shellcheck disable=SC2016 # the unit's sh expands them
    systemd-run --quiet --collect --unit="$unit" --slice=system.slice -p RuntimeMaxSec=60 \
        sh -c 'for i in $(seq "$(nproc)"); do yes ws-pressure >/dev/null & done; wait'
    sleep 2
    if h0=$(usage "$host") && g0=$(usage "$guest"); then
        sleep 10
        h1=$(usage "$host") g1=$(usage "$guest")
        check "35 system.slice outweighs $g's load" outweighs $((h1 - h0)) $((g1 - g0))
        echo "Record: CPU over 10s, system.slice's load $(((h1 - h0) / 1000))ms, $g's $(((g1 - g0) / 1000))ms"
    else
        fail "35 system.slice outweighs $g's load" "no cpu.stat at $host or $guest"
    fi
    systemctl stop "$unit"
}

oom() {
    local g=$1 before after gone since line
    before=$(daemons)
    # A guest's tail holds near all the RAM, so the kernel takes it at any daemon's score: this
    # reads the scores themselves.
    check "35 each daemon of the host's holds -500" scored "$before"
    since=$(date '+%Y-%m-%d %H:%M:%S')
    # The kernel ends it, so it exits non-zero. A timeout bounds a guest whose cap the RAM outlasts.
    timeout 600 incus exec "$g" -- tail /dev/zero >/dev/null 2>&1
    incus exec "$g" -- pkill -xf 'tail /dev/zero'
    after=$(daemons)
    check "35 the kernel ends $g's tail" bash -c "journalctl -k -q --since '$since' | grep -qE 'Killed process [0-9]+ \\(tail\\)'"
    gone=$(lost "$before" "$after")
    if [ -z "$gone" ]; then pass "35 each daemon of the host's lives on"; else
        fail "35 each daemon of the host's lives on" "$(paste -sd ' ' <<<"$gone")"
    fi
    while read -r line; do echo "Record: $line"; done <<<"$after"
}

main() {
    local g=${1:-} part
    [ -n "$g" ] || {
        echo "usage: pressure.sh GUEST [PART...]" >&2
        exit 2
    }
    shift
    [ $# -gt 0 ] || set -- weights latency oom
    for part in "$@"; do
        case $part in
        weights) weights ;;
        latency) latency "$g" ;;
        oom) oom "$g" ;;
        *)
            echo "pressure.sh: no part $part" >&2
            exit 2
            ;;
        esac
    done
    [ "$fails" -eq 0 ]
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
