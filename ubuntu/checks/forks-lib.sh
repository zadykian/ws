# shellcheck shell=bash disable=SC2154 # the script that sources it sets ws and fails.
# What the scripts of forks' checks share (ubuntu/checks/forks.md): forks.sh, forks-life.sh and
# mirrors.sh source it. It prints a line a check, ok, FAIL or info, and lists the host's forks.

path=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin

pass() { printf 'ok   %s\n' "$1"; }
fail() {
    printf 'FAIL %s: %s\n' "$1" "$2"
    fails=$((fails + 1))
}
info() { printf 'info %s\n' "$*"; }

check() {
    local name=$1 out
    shift
    if out=$("$@" 2>&1); then pass "$name"; else fail "$name" "$(printf '%s' "$out" | tail -n 1)"; fi
}

list() { "$ws" ubuntu host guests list | awk -F'\t' 'NF == 3'; }

# forkrun runs CMD in the guest's fork of that label, made as it runs, in at most SECONDS.
forkrun() {
    local seconds=$1 g=$2 label=$3
    shift 3
    timeout "$seconds" incus exec "$g" -- env -i HOME=/root PATH="$path" fork --name "$label" -- "$@"
}

# forks_list prints the host's list: name, parent, label, state and directory a line.
forks_list() { "$ws" ubuntu host forks list; }

# listed_as succeeds where the host's list holds the guest's fork of that label in that state.
listed_as() {
    forks_list | awk -v p="$1" -v l="$2" -v s="$3" '$2 == p && $3 == l && $4 == s { f = 1 } END { exit !f }'
}

# name_of prints the name of the guest's fork of that label.
name_of() { forks_list | awk -v p="$1" -v l="$2" '$2 == p && $3 == l { print $1; exit }'; }

# labels_of prints the labels of the guest's own forks that these checks made. A second argument
# narrows them to the labels that start with it, as one check's.
labels_of() { forks_list | awk -v p="$1" -v x="${2:-ws-check-}" '$2 == p && index($3, x) == 1 { print $3 }'; }

# sweep removes each fork of the guest that these checks made, or that one check made, with the
# forks below it.
sweep() {
    local l
    for l in $(labels_of "$@"); do
        incus exec "$1" -- "$ws" ubuntu guest fork remove --force --tree "$l" >/dev/null 2>&1 || true
    done
}

# refused succeeds where the command exits with the code that the service sets for a refusal.
refused() {
    local want=$1 got=0
    shift
    "$@" >/dev/null 2>&1 || got=$?
    [ "$got" = "$want" ] || {
        echo "the command exited $got, not $want"
        return 1
    }
}

# meminfo prints a field of /proc/meminfo, in kB.
meminfo() { awk -v k="$1:" '$1 == k { print $2 }' /proc/meminfo; }

# begin fails where the host lists no guest, as a loop over none would pass, and returns 2 where
# GUEST is none of the listed.
begin() {
    [ -n "$(list)" ] || {
        fail "a guest is listed" "the host lists none, or its list failed"
        return 1
    }
    list | cut -f1 | grep -qx "$1" || {
        echo "guest=NAME names none of the host's guests" >&2
        return 2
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

# waits runs the command every 3 seconds until it passes, for at most SECONDS.
waits() {
    local seconds=$1 _
    shift
    for _ in $(seq $((seconds / 3 + 1))); do
        "$@" && return 0
        sleep 3
    done
    "$@"
}
