# shellcheck shell=bash
# The cases of ikeward.sh's functions. checks-test.sh sources the file, with its temp dir, its
# stand-ins and expect, so that each file stays under the size cap.
# shellcheck disable=SC2016 # each stand-in's body expands its variables when it runs, not here
# shellcheck disable=SC2154 # tmp and dir are checks-test.sh's, which sources the file

mkdir -p "$tmp/run" "$tmp/resolver"
export WS_RUN=$tmp/run WS_RESOLVER=$tmp/resolver

# ws prints the file ST_OUT and exits ST for status, and exits PLAN for the rest.
stub ws 'case "$*" in "macos ikeward status") cat "${ST_OUT:-/dev/null}"; exit "${ST:-0}" ;; *) exit "${PLAN:-0}" ;; esac'
stub stat 'echo "${OWNER:-root}"'
stub sudo '[ "$1" = -n ] && exit "${TICKET:-1}"; "$@"'

# Trial 14 reads status while on.
printf 'ikeward: on\n' >"$tmp/st-on"

# Trial 12: after a reboot, then after off. The names' files are the resolver's, one of ikeward's.
printf 'nameserver 1.1.1.1\n' >"$tmp/resolver/other"
ST=5 expect "a Mac booted off the VPN" ok nofail ikeward.sh check12 booted
printf '# ikeward\nnameserver 10.9.0.1\n' >"$tmp/resolver/corp"
ST=1 expect "a Mac booted with names' files and no job" ok nofail ikeward.sh check12 booted
ST=5 expect "names' files that status reads as off" fail nofail ikeward.sh check12 booted
ST=0 expect "a Mac booted with the VPN on" fail nofail ikeward.sh check12 booted
ST=5 expect "names' files that stand before off" fail nofail ikeward.sh check12 off
rm "$tmp/resolver/corp"
ST=5 expect "names' files gone after off" ok nofail ikeward.sh check12 off
expect "a call of trial 12 with no state" fail inside ikeward.sh check12

# Trial 13: install leaves nothing in /var/run.
ST=5 expect "an install that leaves no file" ok nofail ikeward.sh check13
mkdir "$tmp/run/ws-ikeward"
ST=5 expect "ikeward's directory in /var/run" fail nofail ikeward.sh check13
rmdir "$tmp/run/ws-ikeward"
: >"$tmp/run/lab.p12"
ST=5 expect "a .p12 in /var/run" fail nofail ikeward.sh check13
rm "$tmp/run/lab.p12"
OWNER=zadykian ST=5 expect "ikeward's directory owned by the user" fail nofail ikeward.sh check13

# Trial 14: setup's run while on, with the plan at 0 and no ticket of sudo.
export ST_OUT=$tmp/st-on
ST=0 expect "a setup run that changes nothing while on" ok nofail ikeward.sh check14
ST=0 TICKET=0 expect "a setup run that left a ticket of sudo" fail nofail ikeward.sh check14
ST=0 PLAN=2 expect "a plan that differs while on" fail nofail ikeward.sh check14
ST=1 expect "a status that fails while on" fail nofail ikeward.sh check14
ST_OUT=/dev/null ST=5 expect "a run that ended ikeward" fail nofail ikeward.sh check14
unset ST_OUT

stub sudo '"$@"'
rm "$tmp/bin/stat"
unset WS_RUN WS_RESOLVER
