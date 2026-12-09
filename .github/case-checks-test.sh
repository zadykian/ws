#!/bin/bash
# Tries case-checks.sh's must and try on commands that pass and fail. A must that fails stops its
# script with an ::error:: line. A try that fails prints a ::warning:: line, and its script goes
# on. Each prints ok where its command passes. CI's lint job runs it.
set -euo pipefail

cases=$(cd "$(dirname "$0")" && pwd)/case-checks.sh
failed=0

# run SCRIPT runs SCRIPT in a shell of the host job's options, with the cases sourced, and prints
# its output, then its exit code.
run() {
    local rc=0 out
    out=$(bash -c "set -euo pipefail; . '$cases'; $1" 2>&1) || rc=$?
    printf '%s\nexit %s\n' "$out" "$rc"
}

# expect NAME SCRIPT WANT fails the test where SCRIPT's output and exit code are not WANT.
expect() {
    local got
    got=$(run "$2")
    if [ "$got" != "$3" ]; then
        printf 'case-checks-test: %s\nwant:\n%s\ngot:\n%s\n' "$1" "$3" "$got" >&2
        failed=1
    fi
}

expect "a must that passes says ok" \
    'must "a case" true; echo after' $'ok: a case\nafter\nexit 0'
expect "a must that fails stops the script" \
    'must "a case" false; echo after' $'::error::a case\nexit 1'
expect "a try that passes says ok" \
    'try "a case" true; echo after' $'ok: a case\nafter\nexit 0'
expect "a try that fails warns, and the script goes on" \
    'try "a case" false; echo after' $'::warning::a case\nafter\nexit 0'
expect "a try passes its arguments whole" \
    'try "a case" test "a b" = "a b"' $'ok: a case\nexit 0'
# The probe starts late in a second of the clock, which SECONDS counts, and ends past the next tick.
# shellcheck disable=SC2016 # run's bash expands them
expect "a waits gives a slow probe its whole bound" \
    'slow() { sleep 0.3; false; }
    until [ "${EPOCHREALTIME#*.}" -gt 800000 ]; do sleep 0.01; done
    start=${EPOCHREALTIME/./}
    ! waits 2 slow && [ $((${EPOCHREALTIME/./} - start)) -ge 2000000 ] && echo whole' $'whole\nexit 0'
expect "an empty fails where its command fails" \
    'must "a case" empty false' $'::error::a case\nexit 1'
expect "an empty fails where its command prints" \
    'must "a case" empty echo a' $'::error::a case\nexit 1'

# Stand-ins for incus and zfs. Each prints its call, so that the steps' order shows. incus lists the
# snapshots in HELD, and zfs fails on a snapshot's name.
bin=$(mktemp -d)
trap 'rm -rf "$bin"' EXIT
cat >"$bin/incus" <<'IN'
#!/bin/bash
case "$*" in
"storage volume snapshot list"*) printf '%s' "${HELD:-}" ;;
*) echo "incus $*" ;;
esac
IN
cat >"$bin/zfs" <<'IN'
#!/bin/bash
echo "zfs $*" >&2
case "$*" in *@*) exit 1 ;; esac
IN
chmod +x "$bin/incus" "$bin/zfs"

expect "a snapshot that leaves the volume out is made, checked and deleted" \
    "PATH=$bin:\$PATH; snapshot_leaves_out vol ds snap" \
    $'incus snapshot create ci snap\nok: a snapshot of ci is made\nzfs list -H -t snapshot -r ds\nok: no snapshot holds the volume\nincus snapshot delete ci snap\nok: the snapshot is deleted\nexit 0'
expect "a snapshot that holds the volume fails the case" \
    "PATH=$bin:\$PATH; HELD=vol/snap snapshot_leaves_out vol ds snap" \
    $'incus snapshot create ci snap\nok: a snapshot of ci is made\nzfs list -H -t snapshot -r ds\n::error::no snapshot holds the volume\nexit 1'
expect "a root that the snapshot lacks fails the case" \
    "PATH=$bin:\$PATH; snapshot_leaves_out vol ds snap root" \
    $'incus snapshot create ci snap\nok: a snapshot of ci is made\nzfs list -H root@snapshot-snap\n::error::the snapshot holds the root\nexit 1'

exit "$failed"
