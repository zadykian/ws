#!/bin/bash
# seward as mise bootstrap copied it: its agent must run that copy as mise's user service, and
# restart where the run copies a new seward. The runner is a virtual machine, so the keys are the
# user's own files in the file store.

set -eo pipefail
# shellcheck source=.github/client-mise.sh
. .github/client-mise.sh

fail=0
# error MESSAGE... prints an ::error:: line, and fails the case at its end.
error() {
    echo "::error::$*"
    fail=1
}

from=$(cd / && mise -C /opt/ws/macos which seward) || error "mise has no seward for /opt/ws"
cmp -s /usr/local/bin/seward "$from" || error "/usr/local/bin/seward is not mise's $from"
owner=$(stat -f '%Su:%Sg %Lp' /usr/local/bin/seward)
[ "$owner" = "root:wheel 755" ] || error "/usr/local/bin/seward is $owner, not root:wheel 755"
pin=$(locked github:zadykian/seward) || error "the Mac's lock holds no seward"
got=$(/usr/local/bin/seward --version) || true
[ "$got" = "seward $pin" ] || error "seward --version prints '$got', not 'seward $pin'"
[ "$fail" = 0 ] || exit 1

label=dev.mise.seward
sock=$HOME/.ssh/seward.sock

# pid prints the agent's pid, which launchd gives once it runs.
pid() { launchctl print "gui/$(id -u)/$label" 2>/dev/null | awk '$1 == "pid" { print $3; exit }'; }

# runs_copy PID succeeds where the process maps /usr/local/bin/seward's own file, by inode. lsof
# keeps the path of a replaced file, so only the inode names the build.
runs_copy() {
    lsof -a -p "$1" -d txt -F i | grep -qx "i$(stat -f %i /usr/local/bin/seward)"
}

# serves waits up to 30 s for the agent's socket to answer ssh-add -L with 0 or 1. Exit 2 says that
# no agent answered, and 1 that it holds no key.
serves() {
    local status
    for _ in $(seq 1 30); do
        status=0
        SSH_AUTH_SOCK=$sock ssh-add -L >/dev/null 2>&1 || status=$?
        [ "$status" -le 1 ] && return 0
        sleep 1
    done
    return 1
}

# up waits up to 30 s for the agent's pid, and prints it.
up() {
    local now
    for _ in $(seq 1 30); do
        now=$(pid) || true
        [ -z "$now" ] || {
            echo "$now"
            return 0
        }
        sleep 1
    done
    return 1
}

first=$(up) || {
    echo "::error::launchd gave $label no pid in 30 s"
    exit 1
}
runs_copy "$first" || error "the agent's pid $first does not run /usr/local/bin/seward"
serves || error "ssh-add -L on $sock exits 2: no agent answers"

# A new pin gives mise a new seward, which the run copies and whose agent it restarts. Another
# program in the copy's place, a new file as the unit writes one, stands for the old build.
if ! sudo install -o root -g wheel -m 0755 /usr/bin/true /usr/local/bin/.seward.ci ||
    ! sudo mv -f /usr/local/bin/.seward.ci /usr/local/bin/seward; then
    echo "::error::could not put another program in /usr/local/bin/seward"
    exit 1
fi
client_bootstrap || {
    echo "::error::mise bootstrap with another program in /usr/local/bin/seward failed"
    exit 1
}
second=$(up) || {
    echo "::error::launchd gave $label no pid after the bootstrap"
    exit 1
}
[ "$second" != "$first" ] || error "the agent kept pid $first where the run copied a new seward"
cmp -s /usr/local/bin/seward "$from" || error "the bootstrap left /usr/local/bin/seward unlike mise's $from"
runs_copy "$second" || error "the restarted agent's pid $second does not run /usr/local/bin/seward"
serves || error "ssh-add -L on $sock exits 2 after the restart"

# keys checks each key in the file store, which the fact .VM chose on this runner.
keys() {
    local name file mode body list agent
    list=$(/usr/local/bin/seward list) || error "seward list exits $?"
    agent=$(SSH_AUTH_SOCK=$sock ssh-add -L) || error "ssh-add -L on $sock exits $?"
    for name in ws-auth ws-sign; do
        printf '%s\n' "$list" | awk -F'\t' -v n="$name" '$1 == n && $4 == "file" { found = 1 } END { exit !found }' ||
            error "seward list names no $name with the store file: $list"
        for file in "$HOME/.ssh/$name" "$HOME/.ssh/$name.pub"; do
            [ "$(stat -f %Su "$file")" = "$(id -un)" ] || error "$file is not the user's"
            mode=600
            [ "$file" = "$HOME/.ssh/$name" ] || mode=644
            [ "$(stat -f %Lp "$file")" = "$mode" ] || error "$file is $(stat -f %Lp "$file"), not $mode"
        done
        # An empty body would match every line, so the .pub must hold one.
        body=$(awk '{ print $2 }' "$HOME/.ssh/$name.pub") || body=
        if [ -z "$body" ]; then
            error "$HOME/.ssh/$name.pub holds no key, or cannot be read"
        else
            printf '%s\n' "$agent" | grep -qF "$body" || error "the agent on $sock does not list $name"
        fi
    done
}
keys

client_bootstrap plan --detailed-exitcode || error "the plan after the restart exited $?, not 0"
exit "$fail"
