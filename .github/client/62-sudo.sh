#!/bin/bash
# sudo's unit, read as the user: sudo_local is root's at 444.
# The runner has no sensor, so pam_tid fails there, and its sudo, which takes no password, runs on.

set -eo pipefail

file=/etc/pam.d/sudo_local
fail=0
owner=$(stat -f '%u:%g:%Lp' "$file" 2>&1) || owner=missing
[ "$owner" = 0:0:444 ] || {
    echo "::error::$file is $owner, not 0:0:444"
    fail=1
}
sudo -n true || {
    echo "::error::sudo -n true fails with $file in place"
    fail=1
}
exit "$fail"
