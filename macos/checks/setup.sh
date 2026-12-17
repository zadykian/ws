#!/bin/bash
# The real Mac's checks of its first run and its shell: trials 1 and 10. Run as the Mac's user,
# not root, as `setup.sh [CHECK...]`, a trial's number each or none for both. It changes nothing.
# The page is macos/checks/README.md.
set -uo pipefail

dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=macos/checks/lib.sh
. "$dir/lib.sh"

check1() {
    check "1 ykman runs" ykman --version
    check "1 colima, docker and its plugins answer" docker_cli
}

docker_cli() {
    colima version >/dev/null && docker --version >/dev/null &&
        docker compose version >/dev/null && docker buildx version >/dev/null
}

check10() {
    # What oh-my-zsh prints at its pinned commit: compfix's warning, and the update's prompt.
    local out asks='insecure (completion-dependent )?directories|would you like to update|time to update'
    out=$(zsh -ic : </dev/null 2>&1)
    if grep -Eqi "$asks" <<<"$out"; then
        fail "10 the shell asks nothing" "$(grep -Ei "$asks" <<<"$out" | head -n 1)"
    else
        pass "10 the shell asks nothing"
    fi
}

main() {
    local arg all=(1 10)
    [ $# -gt 0 ] || set -- "${all[@]}"
    for arg in "$@"; do
        case $arg in
        1) check1 ;;
        10) check10 ;;
        *)
            echo "setup.sh: no check $arg here" >&2
            exit 2
            ;;
        esac
    done
    finish
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
