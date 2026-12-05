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

# Trials 14 and 17 read status while on. The server's tunnel is up, so status exits 1 with the
# guard's warning: alone, beside another, or while ikeward is failing.
printf 'tier=direct\ninterface=utun5\n' >"$tmp/run/ws-tunnel.lab.state"
printf 'ikeward: on\nguard: lab refuses: lab may answer\nwarning: lab answers by its lan path while ikeward is on: run ws macos ikeward off\n' >"$tmp/st-on"
{ cat "$tmp/st-on" && echo 'warning: ikeward is failing, and its log is full'; } >"$tmp/st-more"
sed 's/^ikeward: on$/ikeward: failing, as its status exits 1/; s/ is on:/ is failing:/' "$tmp/st-on" >"$tmp/st-failing"
printf 'ikeward: on\nguard: lab passes: no path\n' >"$tmp/st-quiet"

# Trial 13: a path to the server, and the guard's line.
printf 'ikeward: off\nguard: lab refuses: lab may answer by its direct path\n' >"$tmp/st-refuses"
printf 'ikeward: off\nguard: lab passes: no path\n' >"$tmp/st-passes"
ST_OUT=$tmp/st-refuses ST=5 expect "a guard that refuses" ok nofail ikeward.sh check13
ST_OUT=$tmp/st-passes ST=5 expect "a guard that passes" fail nofail ikeward.sh check13
rm "$tmp/run/ws-tunnel.lab.state"
ST_OUT=$tmp/st-refuses ST=5 expect "daemons with no path" fail nofail ikeward.sh check13
printf 'tier=direct\ninterface=utun5\n' >"$tmp/run/ws-tunnel.lab.state"

# Trial 14: the server comes back while on, then goes away again.
ST_OUT=$tmp/st-on ST=1 expect "a status that warns, naming off" ok nofail ikeward.sh check14
ST_OUT=$tmp/st-quiet ST=1 expect "a status that exits 1 with no warning" fail nofail ikeward.sh check14
ST_OUT=$tmp/st-on ST=0 expect "a warning with status 0" fail nofail ikeward.sh check14
# Down waits for lab's tier, which the guard's line names, to read none. sleep stands in for the
# daemon: it leaves the tier, then drops it.
stub sleep 'exit 0'
ST_OUT=$tmp/st-quiet ST=0 expect "a tier that stays after the server went" fail nofail ikeward.sh check14 down
printf 'ikeward: on\nguard: not read: no server holds the keys\n' >"$tmp/st-unread"
ST_OUT=$tmp/st-unread ST=0 expect "a guard that names no server" fail nofail ikeward.sh check14 down
stub sleep 'printf "tier=none\ninterface=utun5\n" >"$WS_RUN/ws-tunnel.lab.state"'
ST_OUT=$tmp/st-quiet ST=0 expect "a status that passes once the tier is none" ok nofail ikeward.sh check14 down
ST_OUT=$tmp/st-on ST=1 expect "a status that still warns after the server went" fail nofail ikeward.sh check14 down

# Trial 15: after a reboot, then after off. The names' files are the resolver's, one of ikeward's.
printf 'nameserver 1.1.1.1\n' >"$tmp/resolver/other"
ST=5 expect "a Mac booted off the VPN" ok nofail ikeward.sh check15 booted
printf '# ikeward\nnameserver 10.9.0.1\n' >"$tmp/resolver/corp"
ST=1 expect "a Mac booted with names' files and no job" ok nofail ikeward.sh check15 booted
ST=5 expect "names' files that status reads as off" fail nofail ikeward.sh check15 booted
ST=0 expect "a Mac booted with the VPN on" fail nofail ikeward.sh check15 booted
ST=5 expect "names' files that stand before off" fail nofail ikeward.sh check15 off
rm "$tmp/resolver/corp"
ST=5 expect "names' files gone after off" ok nofail ikeward.sh check15 off
expect "a call of trial 15 with no state" fail inside ikeward.sh check15

# Trial 16: install leaves nothing in /var/run.
ST=5 expect "an install that leaves no file" ok nofail ikeward.sh check16
mkdir "$tmp/run/ws-ikeward"
ST=5 expect "ikeward's directory in /var/run" fail nofail ikeward.sh check16
rmdir "$tmp/run/ws-ikeward"
: >"$tmp/run/lab.p12"
ST=5 expect "a .p12 in /var/run" fail nofail ikeward.sh check16
rm "$tmp/run/lab.p12"
OWNER=zadykian ST=5 expect "ikeward's directory owned by the user" fail nofail ikeward.sh check16

# Trial 17: setup's run while on, with the plan at 0 and no ticket of sudo.
export ST_OUT=$tmp/st-on
ST=1 expect "a setup run that changes nothing while on" ok nofail ikeward.sh check17
ST=1 TICKET=0 expect "a setup run that left a ticket of sudo" fail nofail ikeward.sh check17
ST=1 PLAN=2 expect "a plan that differs while on" fail nofail ikeward.sh check17
ST_OUT=$tmp/st-quiet ST=0 expect "a status with no warning of the tunnel" fail nofail ikeward.sh check17
ST_OUT=/dev/null ST=5 expect "a run that ended ikeward" fail nofail ikeward.sh check17
unset ST_OUT

stub sudo '"$@"'
rm "$tmp/bin/stat" "$tmp/bin/sleep"
unset WS_RUN WS_RESOLVER
