#!/bin/bash
# updates' units, read as the user after 28's run, as their checks read. defaults prints a true
# boolean as 1, a false one as 0, and fails where the key is missing. softwareupdated keeps the
# schedule in a store of its own, which softwareupdate --schedule reads.

set -eo pipefail

fail=0
[ "$(defaults read /Library/Preferences/com.apple.commerce AutoUpdate)" = 0 ] ||
    {
        echo "::error::the App Store's AutoUpdate is not 0"
        fail=1
    }
got=$(softwareupdate --schedule 2>&1) || true
case $got in
*" on") ;;
*)
    echo "::error::softwareupdate --schedule reads '$got', not on"
    fail=1
    ;;
esac
for want in AutomaticDownload=1 CriticalUpdateInstall=1 ConfigDataInstall=1 AutomaticallyInstallMacOSUpdates=0; do
    got=$(defaults read /Library/Preferences/com.apple.SoftwareUpdate "${want%=*}" 2>&1) || true
    [ "$got" = "${want#*=}" ] ||
        {
            echo "::error::com.apple.SoftwareUpdate ${want%=*} reads '$got', not ${want#*=}"
            fail=1
        }
done
exit "$fail"
