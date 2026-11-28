# shellcheck shell=bash
# The cases of ikeward.sh's functions. checks-test.sh sources the file, with its temp dir, its
# stand-ins and expect, so that each file stays under the size cap.
# shellcheck disable=SC2016 # each stand-in's body expands its variables when it runs, not here
# shellcheck disable=SC2154 # tmp and dir are checks-test.sh's, which sources the file

mkdir -p "$tmp/run" "$tmp/resolver"
export WS_RUN=$tmp/run WS_RESOLVER=$tmp/resolver

# ws prints the file ST_OUT and exits ST for status, and exits PLAN for the rest. route prints the
# interface that ROUTES gives an address, and tcpdump the lines of PCAP, those to a prefix with a filter.
stub ws 'case "$*" in "macos ikeward status") cat "${ST_OUT:-/dev/null}"; exit "${ST:-0}" ;; *) exit "${PLAN:-0}" ;; esac'
stub route 'a=${4%/*}; i=$(awk -v a="$a" "\$1 == a { print \$2 }" "$ROUTES"); [ -n "$i" ] || exit 1
printf "   route to: %s\n  interface: %s\n      flags: <UP,DONE>\n" "$a" "$i"'
stub tcpdump 'if [ $# -eq 2 ]; then cat "$2"; else p=$(echo "${3##* }" | cut -d. -f1-2).; grep -F "> $p" "$2"; fi; exit 0'
stub stat 'echo "${OWNER:-root}"'
stub sudo '[ "$1" = -n ] && exit "${TICKET:-1}"; "$@"'

# Two daemons' utuns, a route each, the networks 10.1 on a daemon's utun and 10.2 on ikeward's.
printf 'tier=direct\ninterface=utun5\nyielded=\n' >"$tmp/run/ws-tunnel.lab.state"
printf 'tier=none\ninterface=utun6\n' >"$tmp/run/ws-tunnel.edge.state"
printf '10.1.0.0 utun5\n10.2.0.0 utun9\n10.3.0.0 lo0\n10.4.0.0 utun6\n' >"$tmp/routes"
export ROUTES=$tmp/routes
expect "a network on a daemon's utun" ok inside ikeward.sh routed_by_daemon 10.1.0.0/16
expect "a network on another daemon's utun" ok inside ikeward.sh routed_by_daemon 10.4.0.0/16
expect "a network on ikeward's utun, for a daemon" fail inside ikeward.sh routed_by_daemon 10.2.0.0/16
expect "a network with no route, for a daemon" fail inside ikeward.sh routed_by_daemon 10.9.0.0/16
expect "a network on ikeward's utun" ok inside ikeward.sh routed_by_ikeward 10.2.0.0/16
expect "a network on a daemon's utun, for ikeward" fail inside ikeward.sh routed_by_ikeward 10.1.0.0/16
expect "a reject on lo0, for ikeward" fail inside ikeward.sh routed_by_ikeward 10.3.0.0/16

# Trial 11: before on, while on, and the capture.
: >"$tmp/run/ws-tunnel.yield"
ST=5 expect "a switch that waits for on" ok nofail ikeward.sh check11 daemon 10.1.0.0/16 10.4.0.0/16
ST=0 expect "ikeward on, before the switch" fail nofail ikeward.sh check11 daemon 10.1.0.0/16
ST=5 expect "a network that a daemon does not route" fail nofail ikeward.sh check11 daemon 10.2.0.0/16
printf '10.2.0.0/16\n' >"$tmp/run/ws-tunnel.yield"
ST=5 expect "a yield that stands before on" fail nofail ikeward.sh check11 daemon 10.1.0.0/16
ST=0 expect "a switch that is on" ok nofail ikeward.sh check11 on 10.2.0.0/16
ST=5 expect "a switch that is off, read as on" fail nofail ikeward.sh check11 on 10.2.0.0/16
ST=0 expect "a yield that lacks a network" fail nofail ikeward.sh check11 on 10.2.0.0/16 10.5.0.0/16
ST=0 expect "a network that stays on a daemon's utun" fail nofail ikeward.sh check11 on 10.1.0.0/16
expect "a call of trial 11 with no state" fail inside ikeward.sh check11
printf 'IP 192.168.1.5 > 203.0.113.9: ESP\nIP 192.168.1.5 > 203.0.113.9: UDP\n' >"$tmp/pcap-esp"
printf 'IP 192.168.1.5 > 203.0.113.9: ESP\nIP 192.168.1.5 > 10.2.0.7: ICMP\n' >"$tmp/pcap-clear"
: >"$tmp/pcap-empty"
expect "a capture of encrypted packets alone" ok nofail ikeward.sh check11 clear "$tmp/pcap-esp" 10.2.0.0/16 10.1.0.0/16
expect "a capture with a packet in clear" fail nofail ikeward.sh check11 clear "$tmp/pcap-clear" 10.2.0.0/16
expect "an empty capture" fail nofail ikeward.sh check11 clear "$tmp/pcap-empty" 10.2.0.0/16

# Trial 12: a path to the server, and the guard's line.
printf 'ikeward: off\nyield: none\nguard: lab refuses: lab may answer by its direct path\n' >"$tmp/st-refuses"
printf 'ikeward: off\nyield: none\nguard: lab passes: no path\n' >"$tmp/st-passes"
ST_OUT=$tmp/st-refuses ST=5 expect "a guard that refuses" ok nofail ikeward.sh check12
ST_OUT=$tmp/st-passes ST=5 expect "a guard that passes" fail nofail ikeward.sh check12
rm "$tmp/run/ws-tunnel.lab.state"
ST_OUT=$tmp/st-refuses ST=5 expect "daemons with no path" fail nofail ikeward.sh check12
printf 'tier=direct\ninterface=utun5\nyielded=\n' >"$tmp/run/ws-tunnel.lab.state"

# Trial 13: the server comes back while on, then goes away again.
printf 'ikeward: on\nguard: lab refuses: lab may answer\nwarning: lab answers by its direct path while ikeward is on: run ws macos ikeward off\n' >"$tmp/st-warns"
printf 'ikeward: on\nguard: lab passes: no path\n' >"$tmp/st-quiet"
ST_OUT=$tmp/st-warns ST=1 expect "a status that warns, naming off" ok nofail ikeward.sh check13
ST_OUT=$tmp/st-quiet ST=1 expect "a status that exits 1 with no warning" fail nofail ikeward.sh check13
ST_OUT=$tmp/st-warns ST=0 expect "a warning with status 0" fail nofail ikeward.sh check13
ST_OUT=$tmp/st-quiet ST=0 expect "a status that passes after the server went" ok nofail ikeward.sh check13 down
ST_OUT=$tmp/st-warns ST=1 expect "a status that still warns after the server went" fail nofail ikeward.sh check13 down

# Trial 14: after a reboot, then after off. The names' files are the resolver's, one of ikeward's.
rm "$tmp/run/ws-tunnel.yield"
printf '# ikeward\nnameserver 10.9.0.1\n' >"$tmp/resolver/corp"
printf 'nameserver 1.1.1.1\n' >"$tmp/resolver/other"
ST=5 expect "a Mac booted off the VPN" ok nofail ikeward.sh check14 booted 10.1.0.0/16
ST=1 expect "a Mac booted with names' files and no job" ok nofail ikeward.sh check14 booted 10.1.0.0/16
ST=0 expect "a Mac booted with the VPN on" fail nofail ikeward.sh check14 booted 10.1.0.0/16
ST=5 expect "names' files that stand before off" fail nofail ikeward.sh check14 off
rm "$tmp/resolver/corp"
ST=5 expect "names' files gone after off" ok nofail ikeward.sh check14 off
expect "a call of trial 14 with no state" fail inside ikeward.sh check14

# Trial 15: install leaves nothing in /var/run.
ST=5 expect "an install that leaves no file" ok nofail ikeward.sh check15
mkdir "$tmp/run/ws-ikeward"
ST=5 expect "ikeward's directory in /var/run" fail nofail ikeward.sh check15
rmdir "$tmp/run/ws-ikeward"
: >"$tmp/run/lab.p12"
ST=5 expect "a .p12 in /var/run" fail nofail ikeward.sh check15
rm "$tmp/run/lab.p12"
OWNER=zadykian ST=5 expect "ikeward's directory owned by the user" fail nofail ikeward.sh check15

# Trial 16: setup's run while on, with the plan at 0 and no ticket of sudo.
printf '10.2.0.0/16\n' >"$tmp/run/ws-tunnel.yield"
ST=0 expect "a setup run that changes nothing while on" ok nofail ikeward.sh check16
ST=0 TICKET=0 expect "a setup run that left a ticket of sudo" fail nofail ikeward.sh check16
ST=0 PLAN=2 expect "a plan that differs while on" fail nofail ikeward.sh check16
ST=5 expect "a run that ended ikeward" fail nofail ikeward.sh check16
rm "$tmp/run/ws-tunnel.yield"
ST=0 expect "a yield that is gone after the run" fail nofail ikeward.sh check16

stub sudo '"$@"'
rm "$tmp/bin/route" "$tmp/bin/tcpdump" "$tmp/bin/stat"
unset WS_RUN WS_RESOLVER ROUTES
