# shellcheck shell=bash
# The Alpine image of the host job's cases and of the real machine's checks in a guest, by its tag
# and digest. host-checks.sh, guest-checks.sh and ubuntu/checks/guests.sh source it, and guests.sh
# passes it to guest.sh. The Go cases pin it again, in e2e/host's cases_test.go and e2e/guest's
# docker_test.go. A bump changes the three, by hand.
# shellcheck disable=SC2034 # the scripts that source it read image
image=alpine:3.24.3@sha256:be2656061b536c1883c4034790e21d0a09c5aaaf51968b89368a3c0371ea2c9a
