#!/bin/bash
# The Mac's check of sudo's fingerprint: trial 19. Run as the Mac's user, as `sudo.sh`. It reads
# the PAM files alone, and runs no sudo. The page is macos/checks/README.md.
set -uo pipefail

dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=macos/checks/lib.sh
. "$dir/lib.sh"

# pam is where the Mac keeps sudo's PAM files.
pam=${WS_PAM:-/etc/pam.d}

# sudo_local succeeds where sudo_local is the role's file, root's at 444.
sudo_local() {
    local owner
    cmp -s "$pam/sudo_local" "$tree/macos/roles/sudo/files/sudo_local" || {
        echo "$pam/sudo_local is not the role's file"
        return 1
    }
    owner=$(stat -f '%Su:%Sg %Lp' "$pam/sudo_local" 2>&1)
    [ "$owner" = "root:wheel 444" ] || {
        echo "$pam/sudo_local is '$owner', not root:wheel 444"
        return 1
    }
}

# sudo_includes succeeds where the first auth line of macOS's sudo file includes sudo_local.
sudo_includes() {
    awk '$1 == "auth" { ok = $2 == "include" && $3 == "sudo_local"; exit } END { exit !ok }' "$pam/sudo" || {
        echo "$pam/sudo's first auth line does not include sudo_local"
        return 1
    }
}

check19() {
    check "19 sudo_local is the role's, root's at 444" sudo_local
    check "19 sudo's file includes sudo_local first" sudo_includes
    waits "19 run sudo -k, then sudo true, in Terminal.app: Touch ID must ask for a finger"
    waits "19 the same in a Mac pane of Rex: note whether a finger or the password answers"
}

main() {
    [ $# -eq 0 ] || {
        echo "usage: sudo.sh" >&2
        exit 2
    }
    check19
    finish
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
