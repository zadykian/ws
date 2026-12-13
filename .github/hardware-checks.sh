#!/bin/bash
# The host job's cases of the hardware that the runner lacks, as root on the host. Its argument is
# the first setup's log (.github/workflows/README.md#the-host-job).
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

log=$1

# The runner's board is no fans' board, so the fans' units are off by their fact: no service, no
# config and no driver.
must "no ws-fans service" test ! -e /etc/systemd/system/ws-fans.service
must "no fans config" test ! -e /etc/ws/fans.json
must "no fans driver" bash -c "! (dkms status 2>/dev/null | grep -q nct6687)"
must "the runner has no TPM, so the lockout guard is off" bash -c \
    "test ! -e /dev/tpmrm0 && grep -qF 'guard/sshagent-lockout: off on this machine' '$log'"
# mise writes no unit that reads in sync, as an off one does, so the log holds no line of the role's.
# A read of its last unit gives the reason. The TPM's guard sits between units that the run writes,
# so the log holds its line.
must "the runner has no wireless link, so the wifi role is off" bash -c "cd /opt/ws/ubuntu/host &&
    /usr/local/bin/ws unit read state/wifi-power-save 2>&1 | grep -qF 'state/wifi-power-save: off on this machine, as its wireless is not \"yes\"'"
