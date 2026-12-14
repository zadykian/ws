# shellcheck shell=bash disable=SC2154 # checks-test.sh sets tmp and here.
# The cases of guests.sh and guest.sh. checks-test.sh sources the file, with expect, the
# stand-ins and the wrappers.

# A guest's run is a failure where incus fails or the script exits non-zero, with no FAIL line.
# fails_after runs a check on guest g1 and prints the count of failures.
fails_after() {
    # shellcheck disable=SC2329 # the checks call it
    guests() { echo g1; }
    "$@" >/dev/null 2>&1
    # shellcheck disable=SC2154 # guests.sh sets it
    [ "$fails" -gt 0 ]
}
expect "a guest's run that passes" fail guest_side fails_after check1
expect "a run of check 9 that passes" fail guest_side fails_after check9
PUSH=1 expect "a push that fails" ok guest_side fails_after check1
RUN=1 expect "a run that exits 1 with no FAIL line" ok guest_side fails_after check1
RUN=1 expect "the same on check 9" ok guest_side fails_after check9
# runs_with_image runs check 1 on g1 and succeeds where the guest's script took .github/alpine.sh's
# image ahead of the check.
runs_with_image() {
    local want
    want=$(
        # shellcheck source=.github/alpine.sh
        . "$here/../../.github/alpine.sh"
        echo "$image"
    )
    [ -n "$want" ] || return 1
    # shellcheck disable=SC2329 # check1 calls it
    guests() { echo g1; }
    check1 >/dev/null 2>&1
    grep -qxF "exec g1 -- bash /root/ws-guest-checks.sh image=$want 1" "$tmp/ran"
}
RAN=$tmp/ran expect "a guest's run takes the image" ok guest_side runs_with_image
# no_image runs guest.sh's check 1 with no image, which it refuses before any check.
no_image() {
    local out status
    out=$(main 1 2>&1)
    status=$?
    [ "$status" -eq 2 ] && [ "$out" = 'guest.sh: no image=IMAGE, which guests.sh passes from .github/alpine.sh' ]
}
expect "a guest's run with no image" ok guest no_image
expect "a guest whose mise lists no fnox" ok guest_side no_fnox g1
TOOLS='fnox 1.9.0' expect "a guest whose mise lists fnox" fail guest_side no_fnox g1
MISE=1 expect "a guest whose mise fails" fail guest_side no_fnox g1
