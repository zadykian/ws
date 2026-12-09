# shellcheck shell=bash
# The host job's two kinds of case, which host-checks.sh and guest-checks.sh source and never run
# (.github/workflows/host.md). A must fails the job, and a try warns alone.

fail() {
    echo "::error::$*"
    exit 1
}

# must NAME COMMAND... stops the script where COMMAND fails.
must() {
    local name=$1
    shift
    "$@" || fail "$name"
    echo "ok: $name"
}

# exits CODE COMMAND... holds where the command exits CODE. A case that reads its standard error runs
# a command that keeps it.
exits() { if "${@:2}"; then [ "$1" = 0 ]; else [ $? = "$1" ]; fi; }

# waits SECONDS COMMAND... runs the command every WAITS_STEP seconds, 1 where unset, until it passes
# or at least SECONDS are out: bash's SECONDS counts whole seconds of the clock. A probe that runs
# under bash -c needs declare -f waits.
waits() {
    local end=$((SECONDS + $1))
    shift
    until "$@"; do
        [ "$SECONDS" -le "$end" ] || return 1
        sleep "${WAITS_STEP:-1}"
    done
}

# try NAME COMMAND... warns where COMMAND fails, and the script goes on. Only a case that waits on a
# service outside the runner is one, as the job's page lists.
try() {
    local name=$1
    shift
    if "$@"; then
        echo "ok: $name"
    else
        echo "::warning::$name"
    fi
}

# call COMMAND... runs the command unbounded. A script that bounds its calls, as fork/lib.sh, defines
# it again after it sources this file.
call() { "$@"; }

# empty COMMAND... holds where the command passes and prints nothing. A list that fails prints
# nothing too, so it fails.
empty() {
    local out
    out=$("$@") && [ -z "$out" ]
}

# volume_snapshots VOLUME DATASET lists the volume's snapshots by Incus and by ZFS, which print nothing
# for none.
volume_snapshots() {
    incus storage volume snapshot list ws "$1" --format csv || return
    zfs list -H -t snapshot -r "$2" || return
}

# snapshot_leaves_out VOLUME DATASET SNAPSHOT [ROOT] makes a snapshot of ci, checks that no snapshot holds
# the volume, and deletes it. With ROOT, a ZFS dataset, it checks first that the snapshot holds it.
snapshot_leaves_out() {
    must "a snapshot of ci is made" call incus snapshot create ci "$3"
    if [ -n "${4:-}" ]; then must "the snapshot holds the root" zfs list -H "$4@snapshot-$3"; fi
    must "no snapshot holds the volume" empty volume_snapshots "$1" "$2"
    must "the snapshot is deleted" call incus snapshot delete ci "$3"
}
