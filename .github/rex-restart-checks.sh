#!/bin/bash
# The host job's cases of root's Rex server in main, as root on the host
# (ubuntu/roles/rex/README.md#a-reboot). They run last, as the cases before count on a main that never
# restarted.
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

label=ws-restart-check

# in_main runs a command in main as root, with no session's env: Rex finds root's socket by the uid.
in_main() { incus exec main -- env -i HOME=/root PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin "$@"; }
# enabled holds where root's systemd in main says its rex.socket is enabled.
enabled() { [ "$(in_main systemctl --user -M root@ is-enabled rex.socket)" = enabled ]; }
# listed holds where rex ls in main lists the session.
listed() { in_main rex ls | awk -v label="$label" '$1 == label { found = 1 } END { exit !found }'; }
# active holds where root's rex.socket in main is active, which lingering starts at boot.
active() { in_main systemctl --user -M root@ is-active --quiet rex.socket; }
# exit_empty_off holds where the socket's server in main runs on when it holds no session. grep reads
# the whole status, as pipefail would fail on a status cut short.
exit_empty_off() { in_main rex server status | grep -x 'exit-empty: false' >/dev/null; }

# enabled is rex-server's check, which the plan to 0 ran before. It stays as the restart's
# precondition.
must "root's rex.socket is enabled in main" enabled
must "rex ls answers in main" in_main rex ls
must "rex makes a session in main" in_main rex new "$label" --cwd /root
must "rex lists the session" listed
must "main restarts" timeout 300 incus restart main
must "root's rex.socket listens within 2 minutes after main restarts" waits 120 active
must "rex lists the session after main restarts" listed
must "the socket's server answers, which runs on when empty" exit_empty_off
