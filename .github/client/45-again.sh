#!/bin/bash
# A second mise bootstrap must call sudo not once, as a run that changes nothing asks no password.

set -eo pipefail
# shellcheck source=.github/client-mise.sh
. .github/client-mise.sh

# updates-software's keys and softwareupdate's schedule, as the second run finds them. Where that
# unit runs again below, a read other than the unit leaves is one a daemon changed. A failed read
# as the user, as the unit's check runs it, is a schedule that root alone can read.
for key in AutomaticDownload CriticalUpdateInstall ConfigDataInstall AutomaticallyInstallMacOSUpdates; do
    echo "com.apple.SoftwareUpdate $key: $(defaults read /Library/Preferences/com.apple.SoftwareUpdate "$key" 2>&1)"
done
schedule=$(softwareupdate --schedule 2>&1) && status=0 || status=$?
echo "softwareupdate --schedule as the user: $schedule, exit $status"
echo "softwareupdate --schedule as root: $(sudo -n softwareupdate --schedule 2>&1)"

fail=0
client_mark
client_bootstrap || {
    echo '::error::the second mise bootstrap failed'
    exit 1
}
calls=$(client_calls)
if [ "$calls" != 0 ]; then
    echo "::error::the second mise bootstrap called sudo $calls times, not once"
    fail=1
fi
client_bootstrap plan --detailed-exitcode || {
    echo "::error::the plan exited $?, not 0"
    fail=1
}
if ! out=$(ws macos cable --check 2>&1) || [ -n "$out" ]; then
    echo "::error::ws macos cable --check is not in sync:"
    printf '%s\n' "$out"
    fail=1
fi
exit "$fail"
