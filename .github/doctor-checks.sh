#!/bin/bash
# The host job's cases of ws ubuntu host doctor, as root after the guests' cases. See
# .github/workflows/README.md#the-host-job and ubuntu/roles/doctor/README.md.
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

# The runner's image may ask for a reboot that no job takes, so a mise file of the job's skips the
# check reboot there. The trap removes it, as notify-checks.sh writes its own and fails on this one.
local=/opt/ws/ubuntu/host/mise.local.toml
[ ! -e "$local" ] || fail "$local stands before the cases"
trap 'rm -f -- "$local"' EXIT
if [ -e /run/reboot-required ]; then
    install -m 0644 /dev/stdin "$local" <<'EOF'
# The runner asks for a reboot that no job takes: the check skips on Linux.
[doctor.checks.reboot]
description = "an upgrade that needs a reboot has one scheduled"
run = "true"
timeout = "5s"
os = ["macos"]
EOF
fi
# doctor_passes runs the doctor. Where it fails it prints what its checks' reads say, as mise
# discards a check's own output.
doctor_passes() {
    /usr/local/bin/ws ubuntu host doctor && return
    systemctl list-units --state=failed --no-legend --plain || true
    (cd /opt/ws/ubuntu/host && /usr/local/bin/ws unit active) || true
    /usr/local/bin/ws ubuntu host guests check || true
    for read in smart space snapshots; do /usr/local/bin/ws ubuntu host disks "$read" || true; done
    /usr/local/bin/ws ubuntu host names check || true
    /usr/local/bin/ws ubuntu host caddy check || true
    return 1
}
# doctor_json holds where the report lists each check of the host's, and none fails or errs.
doctor_json() {
    /usr/local/bin/ws ubuntu host doctor --json | python3 -c '
import json, sys
report = json.load(sys.stdin)
status = {c["name"]: c["status"] for c in report["checks"]}
missing = {"services", "units", "failed", "reboot", "tailnet", "guests", "ikeward", "names", "caddy",
           "disks-smart", "disks-pool", "disks-space", "disks-snapshots"} - status.keys()
failing = sorted(n for n, s in status.items() if s in ("fail", "error"))
if report["errors"] or missing or failing:
    sys.exit("errors %s, missing %s, failing %s" % (report["errors"], sorted(missing), failing))
'
}
must "the doctor passes on the set-up host" doctor_passes
must "the doctor's JSON lists each check, and none fails" doctor_json
# doctor_unit runs the timer's service, whose doctor must pass in systemd's environment. The unit
# succeeds on any verdict, so the case reads the run's line of the verdict in the journal, which may
# lag the unit's end. On a fail it prints that run's journal whole, as the report outgrows a fixed
# count of lines.
verdict_logged() {
    journalctl --no-pager -q -o cat _SYSTEMD_INVOCATION_ID="$1" | grep -xF 'the doctor passes' >/dev/null
}
doctor_unit() {
    local id
    if systemctl start ws-doctor.service; then
        id=$(systemctl show -P InvocationID ws-doctor.service)
        waits 10 verdict_logged "$id" && return
    fi
    id=$(systemctl show -P InvocationID ws-doctor.service) || true
    journalctl --no-pager -q INVOCATION_ID="$id" + _SYSTEMD_INVOCATION_ID="$id" || true
    return 1
}
must "the doctor's timer waits for its hour" systemctl is-active --quiet ws-doctor.timer
must "the doctor's unit runs it, and it passes there" doctor_unit
