#!/bin/bash
# The Mac's check of gpg: trial 9. Run as the Mac's user, as `tools.sh 9`. It changes nothing.
# The page is macos/checks/README.md.
set -uo pipefail

dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=macos/checks/lib.sh
. "$dir/lib.sh"

check9() {
    check "9 gpg's agent answers" gpg-connect-agent /bye
}

main() {
    [ "$*" = 9 ] || {
        echo "usage: tools.sh 9" >&2
        exit 2
    }
    check9
    finish
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
