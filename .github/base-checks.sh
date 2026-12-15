#!/bin/bash
# The host job's cases of the host's base system, as root on the host after setup
# (.github/workflows/README.md#the-host-job). They cover apt's reboot, cores, zram and Fresh.
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

must "apt reboots the host after an upgrade that asks for it" \
    bash -c "apt-config dump | grep -qF 'Unattended-Upgrade::Automatic-Reboot \"true\";'"

# A crash leaves no core, though root raises its own limit: the pipe to false keeps none, and apport,
# masked, writes none to /var/crash. The same holds in a guest, whose core settings are the host's.
no_core() {
    local dir crashes
    dir=$(mktemp -d)
    crashes=$(ls -A /var/crash 2>/dev/null || true)
    (cd "$dir" && bash -c "ulimit -c unlimited 2>/dev/null; kill -SEGV \$\$") || true
    [ -z "$(ls -A "$dir")" ] && [ "$(ls -A /var/crash 2>/dev/null || true)" = "$crashes" ]
}
must "apport is masked" test "$(systemctl is-enabled apport.service || true)" = masked
must "a crash on the host leaves no core" no_core
must "a crash in the guest leaves no core" incus exec main -- bash -c "$(declare -f no_core); no_core"
must "zram is the one swap" test "$(swapon --show=NAME --noheadings)" = /dev/zram0
must "Fresh loads its config, and a login shell names it the editor" "$(dirname "$0")/fresh-checks.sh"
