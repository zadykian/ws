#!/bin/bash
# The fork cases of remove, through fork remove in ci. ci's repository holds a commit and a dirty
# file that its forks are born with, which guard none. A fork's own change or commit guards it, and
# --force and --tree take what the guard and a fork's forks refuse. A trap removes the forks.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

# gone removes ci's fork of each label, with its subtree and its work, or by Incus where that fails.
gone() {
    local label name
    for label in "$@"; do
        name=$(labelled "$label") || continue
        [ -n "$name" ] || continue
        boot incus exec ci -- /usr/local/bin/ws ubuntu guest fork remove --force --tree "$name" >/dev/null 2>&1 ||
            incus delete --force "$name" >/dev/null 2>&1 || true
    done
}
# made makes ci's fork of the label $1 for /root/g, and prints its name.
made() { boot incus exec ci -- /usr/local/bin/fork --name "$1" --dir /root/g -- true >/dev/null 2>&1 && labelled "$1"; }
# in_fork runs a shell line in /root/g of the fork $1.
in_fork() { boot incus exec ci -- /usr/local/bin/ws ubuntu guest fork exec "$1" -- sh -c "cd /root/g && $2"; }
# remove runs fork remove in ci with the arguments, and keeps its stderr in $tmp/err.
remove() { boot incus exec ci -- /usr/local/bin/ws ubuntu guest fork remove "$@" 2>"$tmp/err"; }
# listed says whether ci lists the fork $1.
listed() { guest_fork list | awk -v name="$1" '$1 == name { found = 1 } END { exit !found }'; }
tmp=$(mktemp -d)
trap 'gone g0 g1 g2 t1; rm -rf "$tmp"' EXIT

must "ci holds a repository with a commit and a dirty file" call incus exec ci -- sh -c \
    'mkdir -p /root/g && cd /root/g && git init -q && git -c user.name=ci -c user.email=ci@ci.invalid \
    commit -q --allow-empty -m one && echo x >dirty'
g0=$(made g0)
must "a fork with its parent's dirt alone goes" remove "$g0"
must "ci lists it no more" bash -c "$(declare -f listed guest_fork call); ! listed $g0"

g1=$(made g1)
must "the fork changes a file" in_fork "$g1" 'echo y >new'
must "remove refuses a fork with a changed file, with exit 3" bash -c "$(declare -f remove boot); tmp=$tmp
    rc=0; remove $g1 || rc=\$?; [ \$rc = 3 ]"
must "the refusal names the repository" grep -q /root/g "$tmp/err"
must "ci lists the fork still" bash -c "$(declare -f listed guest_fork call); listed $g1"
must "--force removes it" remove --force "$g1"

g2=$(made g2)
must "the fork commits" in_fork "$g2" 'git -c user.name=ci -c user.email=ci@ci.invalid commit -q --allow-empty -m two'
must "remove refuses a fork with a commit that no remote holds" bash -c "$(declare -f remove boot); tmp=$tmp
    rc=0; remove $g2 || rc=\$?; [ \$rc = 3 ] && grep -q 'commits no remote holds' $tmp/err"
must "--force removes it" remove --force "$g2"

t1=$(made t1)
must "the fork makes a fork of its own" boot incus exec ci -- /usr/local/bin/ws ubuntu guest fork exec "$t1" -- \
    /usr/local/bin/fork --name t2 -- true
t2=$(guest_fork list | awk -v parent="$t1" '$2 == parent { print $1 }')
must "ci lists the fork's fork" test -n "$t2"
must "remove refuses a fork with forks, with exit 3" bash -c "$(declare -f remove boot); tmp=$tmp
    rc=0; remove $t1 || rc=\$?; [ \$rc = 3 ] && grep -q $t2 $tmp/err"
must "--tree removes both, the deepest first" bash -c "$(declare -f remove boot); tmp=$tmp
    [ \"\$(remove --tree $t1)\" = \"\$(printf 'fork: removed %s\nfork: removed %s' $t2 $t1)\" ]"
