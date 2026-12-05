#!/bin/bash
# The host job's cases of root's Rex server in the guest ci, as root on the host. They run last, as
# the cases before count on a ci that never restarted (.github/workflows/host.md). A session made in
# ci is listed again after ci restarts (ubuntu/roles/rex/README.md#a-reboot).
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

label=ws-restart-check

# in_ci runs a command in ci as root, with no session's env: Rex finds root's socket by the uid.
in_ci() { incus exec ci -- env -i HOME=/root PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin "$@"; }
# enabled holds where root's systemd in ci says its rex.socket is enabled.
enabled() { [ "$(in_ci systemctl --user -M root@ is-enabled rex.socket)" = enabled ]; }
# listed holds where rex ls in ci lists the session.
listed() { in_ci rex ls | awk -v label="$label" '$1 == label { found = 1 } END { exit !found }'; }
# listening waits up to 2 minutes for root's rex.socket in ci, which lingering starts at boot.
listening() {
    for _ in $(seq 60); do
        in_ci systemctl --user -M root@ is-active --quiet rex.socket && return 0
        sleep 2
    done
    return 1
}
# exit_empty_off holds where the socket's server in ci runs on when it holds no session. grep reads
# the whole status, as pipefail would fail on a status cut short.
exit_empty_off() { in_ci rex server status | grep -x 'exit-empty: false' >/dev/null; }

# enabled is rex-server's check, which the plan to 0 ran before. It stays as the restart's
# precondition.
must "root's rex.socket is enabled in ci" enabled
must "rex ls answers in ci" in_ci rex ls
must "rex makes a session in ci" in_ci rex new "$label" --cwd /root
must "rex lists the session" listed
must "ci restarts" timeout 300 incus restart ci
must "root's rex.socket listens after ci restarts" listening
must "rex lists the session after ci restarts" listed
must "the socket's server answers, which runs on when empty" exit_empty_off
