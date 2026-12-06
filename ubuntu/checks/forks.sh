#!/bin/bash
# The real machine's checks of forks, as root on the host: ubuntu/checks/forks.md. Run as
#
#   forks.sh CHECK... guest=NAME [count=N]
#
# CHECK is a check's number on the page. 19 makes as many forks of the guest at once as WS_FORKS lets
# run, each with a container up, and tries the caps. Set WS_FORKS by hand first, as the page says.
# 21 is the GPU in a fork beside its parent's use of it. 26 is a full pool: count forks (4 by
# default) write till the pool refuses one. It prints a line a check, ok or FAIL, and exits 1 where
# any fails. A trap removes the forks that it made, whose labels start with ws-check-.
set -uo pipefail

fails=0
ws=/usr/local/bin/ws
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
count=4
guest=''
work=

# shellcheck source=ubuntu/checks/forks-lib.sh
. "$here/forks-lib.sh"
# shellcheck source=ubuntu/checks/forks-pool.sh
. "$here/forks-pool.sh"

# bounds_of prints running, total and depth from the line of reload: the bounds that the service holds.
bounds_of() {
    local got
    got=$(printf '%s\n' "$1" | sed -n 's/.*holds running \([0-9][0-9]*\), total \([0-9][0-9]*\), depth \([0-9][0-9]*\).*/\1 \2 \3/p')
    [ -n "$got" ] && printf '%s\n' "$got"
}

# memory_ok succeeds where a tenth of the memory, at least, is available: the sizes as kB.
memory_ok() {
    [ $(($2 * 10)) -ge "$1" ] || {
        echo "$2 kB of $1 kB are available"
        return 1
    }
}

# marked succeeds where the fork's mark is its own name: a clone of a fork holds its parent's first.
marked() {
    local got
    got=$(incus exec "$1" -- cat /etc/ws/fork 2>&1) && [ "$got" = "$1" ] || {
        echo "$1 holds '$got' as its mark"
        return 1
    }
}

# rex_idle succeeds where root's Rex socket in the fork is inactive, as its mark keeps it.
rex_idle() { [ "$(incus exec "$1" -- systemctl --user -M root@ is-active rex.socket 2>/dev/null)" = inactive ]; }

# container_up succeeds where the fork's Docker runs a container.
container_up() { [ -n "$(incus exec "$1" -- docker ps -q 2>/dev/null)" ]; }

# usage_of prints what the fork's memory and the pool hold, for the info lines.
usage_of() {
    printf '%s: %s, root used %s bytes\n' "$1" "$(incus info "$1" | awk -F': *' '/Memory \(current\)/ { print $2; exit }')" \
        "$(zfs get -Hp -o value used "ws/containers/$1")"
}

# made starts the forks of labels PREFIX-1 to PREFIX-N together, each with a container up, and waits
# for them. A fork that fails to start leaves its exit code in work, which the check reads.
made() {
    local g=$1 prefix=$2 n=$3 k pids=()
    for k in $(seq "$n"); do
        {
            forkrun 900 "$g" "$prefix-$k" docker run -d busybox sleep infinity >"$work/make-$k" 2>&1
            echo $? >"$work/make-$k.rc"
        } &
        pids+=($!)
    done
    wait "${pids[@]}"
}

# started succeeds where the Kth fork of the sixteen was made, and says what its start printed else.
started() {
    [ "$(cat "$work/make-$1.rc" 2>/dev/null)" = 0 ] || {
        tail -n 1 "$work/make-$1" 2>/dev/null
        return 1
    }
}

# each_fork checks one fork of the sixteen: its start, its list line, its mark, Rex and its container.
each_fork() {
    local g=$1 label=$2 n
    check "19 $label's start passed" started "${label##*-}"
    check "19 the host lists $label running" listed_as "$g" "$label" running
    n=$(name_of "$g" "$label")
    [ -n "$n" ] || return 0
    check "19 $n holds its own name as its mark" marked "$n"
    check "19 $n's Rex socket is inactive" rex_idle "$n"
    check "19 $n runs a container" container_up "$n"
    info "$(usage_of "$n")"
}

# stop_label stops the guest's fork of that label by the host's command, as a person would.
stop_label() { "$ws" ubuntu host forks stop "$(name_of "$1" "$2")"; }

# running_label prints the Nth label of the guest's running forks of check 19.
running_label() { forks_list | awk -v p="$1" '$2 == p && $3 ~ /^ws-check-19-[0-9]+$/ && $4 == "running" { print $3 }' | sed -n "${2}p"; }

# stop_one stops a fork of the sixteen that still runs, as a person would. A create at total
# removes the oldest, so no label is sure to be left.
stop_one() {
    local n
    n=$(running_label "$1" 1)
    [ -n "$n" ] || {
        echo "no fork of the checks runs"
        return 1
    }
    stop_label "$1" "$n"
}

# stop_ours stops each fork of these checks that runs, the deepest first, and no other fork.
stop_ours() {
    local names
    mapfile -t names < <(forks_list | awk '$3 ~ /^ws-check-/ && $4 == "running" { print $1 }' | tac)
    [ ${#names[@]} -eq 0 ] || "$ws" ubuntu host forks stop "${names[@]}"
}

# none_run succeeds where no fork of these checks runs.
none_run() {
    local running
    running=$(forks_list | awk '$3 ~ /^ws-check-/ && $4 == "running" { print $1 }')
    [ -z "$running" ] || {
        echo "still running: $running"
        return 1
    }
}

# within succeeds where the forks' count is at most the total of WS_FORKS.
within() {
    [ "$2" -le "$1" ] || {
        echo "$2 forks exist, and total is $1"
        return 1
    }
}

# born_lines prints the birth and the name of each fork of these checks. A create at total takes
# the oldest by that order: the birth, then the name by bytes.
born_lines() {
    local n
    for n in $(forks_list | awk '$3 ~ /^ws-check-/ { print $1 }'); do
        printf '%s %s\n' "$(incus config get "$n" user.ws.born)" "$n"
    done | LC_ALL=C sort
}

# oldest_went succeeds where the file's first line, the oldest fork, is the one fork that the host's
# list lost since the file was made.
oldest_went() {
    local gone oldest
    oldest=$(head -n 1 "$1" | cut -d' ' -f2)
    gone=$(comm -23 <(cut -d' ' -f2 "$1" | LC_ALL=C sort) <(forks_list | awk '{ print $1 }' | LC_ALL=C sort) | tr '\n' ' ')
    [ "$gone" = "$oldest " ] || {
        echo "the forks gone: '${gone:-none}', the oldest was $oldest"
        return 1
    }
}

# nested runs, in the fork of the label, a fork of its own of the label, and in that another.
nested() { forkrun 900 "$1" "$2" "$ws" ubuntu guest fork run --name "$3" -- "${@:4}"; }

check19() {
    local g=$1 line running total depth k parent
    line=$("$ws" ubuntu host forks reload 2>&1) || {
        fail "19 the service reloads" "$line"
        return
    }
    read -r running total depth < <(bounds_of "$line") || {
        fail "19 the reload prints the bounds" "$line"
        return
    }
    info "$g makes $running forks at once: total $total, depth $depth"
    info "memory $(meminfo MemTotal) kB, available $(meminfo MemAvailable) kB; pool $(zpool list -Hp -o size,allocated,free ws | tr '\t' ' ')"
    made "$g" ws-check-19 "$running"
    for k in $(seq "$running"); do each_fork "$g" "ws-check-19-$k"; done
    check "19 a tenth of the memory is available" memory_ok "$(meminfo MemTotal)" "$(meminfo MemAvailable)"
    check "19 one more fork at running exits 75" refused 75 forkrun 900 "$g" ws-check-19-over true
    check "19 a stop of one fork" stop_label "$g" ws-check-19-1
    check "19 one more fork passes after it" forkrun 900 "$g" ws-check-19-more true
    check "19 a stop of another fork" stop_label "$g" ws-check-19-2
    born_lines >"$work/born"
    check "19 a fork at total passes" forkrun 900 "$g" ws-check-19-last true
    check "19 it removed the oldest clean fork, and no other" oldest_went "$work/born"
    check "19 the forks stay within total" within "$total" "$(forks_list | wc -l)"
    check "19 a stop of a third fork" stop_one "$g"
    check "19 a stop of a fourth fork" stop_one "$g"
    parent=$(running_label "$g" 1)
    check "19 a fork of a fork passes" nested "$g" "$parent" ws-check-19-d2 true
    check "19 a fork below depth exits 77" refused 77 nested "$g" "$parent" ws-check-19-d2 "$ws" ubuntu guest fork run --name ws-check-19-d3 -- true
    check "19 a stop of each fork that runs" stop_ours
    check "19 none of the forks runs" none_run
    sweep "$g"
    check "19 each of the forks is removed" test -z "$(labels_of "$g")"
}

# holds_gpu succeeds where the instance holds the host's GPU as a device.
holds_gpu() { incus config device show "$1" | grep -q '^gpu:'; }

check21() {
    local g=$1 n
    holds_gpu "$g" || {
        fail "21 $g holds the GPU" "its devices list no gpu"
        return
    }
    forkrun 900 "$g" ws-check-21 true || {
        fail "21 a fork of $g is made" "the service refused it"
        return
    }
    n=$(name_of "$g" ws-check-21)
    check "21 $n holds the gpu device" holds_gpu "$n"
    "$here/guests.sh" 2 "guest=$g" "guest=$n" || fails=$((fails + 1))
}

main() {
    local arg status=0
    [ $# -gt 0 ] || {
        echo "usage: forks.sh CHECK... guest=NAME [count=N]" >&2
        return 2
    }
    for arg in "$@"; do
        case $arg in
        guest=*) guest=${arg#*=} ;;
        count=*) count=${arg#*=} ;;
        esac
    done
    begin "$guest" || return
    work=$(mktemp -d)
    trap 'sweep "$guest"; rm -rf "$work"' EXIT
    for arg in "$@"; do
        case $arg in
        19) check19 "$guest" ;;
        21) check21 "$guest" ;;
        26) check26 "$guest" ;;
        guest=* | count=*) ;;
        *)
            echo "forks.sh: no check $arg here" >&2
            status=2
            break
            ;;
        esac
    done
    [ "$status" -eq 0 ] || return "$status"
    [ "$fails" -eq 0 ]
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
