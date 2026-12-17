#!/bin/bash
# The Mac's check of sudo's PAM file: trial 16. Run as the Mac's user, as `sudo.sh`. It reads
# the PAM files alone, and runs no sudo. The page is macos/checks/README.md.
set -uo pipefail

dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=macos/checks/lib.sh
. "$dir/lib.sh"

# pam is where the Mac keeps sudo's PAM files.
pam=${WS_PAM:-/etc/pam.d}

# sudo_includes succeeds where the first auth line of macOS's sudo file includes sudo_local.
sudo_includes() {
    awk '$1 == "auth" { ok = $2 == "include" && $3 == "sudo_local"; exit } END { exit !ok }' "$pam/sudo" || {
        echo "$pam/sudo's first auth line does not include sudo_local"
        return 1
    }
}

check16() {
    check "16 sudo's file includes sudo_local first" sudo_includes
}

main() {
    [ $# -eq 0 ] || {
        echo "usage: sudo.sh" >&2
        exit 2
    }
    check16
    finish
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
