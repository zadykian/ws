# shellcheck shell=bash
# The cases of ikeward.sh's functions. checks-test.sh sources the file, with its temp dir, its
# stand-ins and expect, so that each file stays under the size cap.
# shellcheck disable=SC2016 # each stand-in's body expands its variables when it runs, not here
# shellcheck disable=SC2154 # tmp and dir are checks-test.sh's, which sources the file

mkdir -p "$tmp/run" "$tmp/resolver"
export WS_RUN=$tmp/run WS_RESOLVER=$tmp/resolver

# ws prints the file ST_OUT and exits ST for status, and exits PLAN for the rest. tcpdump prints the
# lines of PCAP, those to a prefix with a filter.
stub ws 'case "$*" in "macos ikeward status") cat "${ST_OUT:-/dev/null}"; exit "${ST:-0}" ;; *) exit "${PLAN:-0}" ;; esac'
# route answers from ROUTES, a line a route: its prefix, its interface, and REJECT for a reject. With
# a mask it answers with that prefix's own route, and with none with the narrowest that holds the
# address. Either answers with the default route where no route fits, as a Mac's does.
stub route "$(
    cat <<'ROUTE'
awk -v dst="$4" '
function num(a, f) { split(a, f, "."); return ((f[1] * 256 + f[2]) * 256 + f[3]) * 256 + f[4] }
BEGIN { masked = dst ~ /\// }
{ split($1, p, "/"); s = 2 ^ (32 - p[2]) }
masked && $1 == dst || !masked && p[2] > bits && int(num(p[1]) / s) == int(num(dst) / s) {
    bits = p[2]; to = p[1]; via = $2; flags = $3 == "REJECT" ? "UP,DONE,REJECT,STATIC" : "UP,DONE,STATIC"
}
END {
    if (to == "") { to = "default"; via = "en0"; flags = "UP,GATEWAY,DONE,STATIC" }
    printf "destination: %s\n  interface: %s\n      flags: <%s>\n", to, via, flags
}' "$ROUTES"
ROUTE
)"
stub tcpdump 'if [ $# -eq 2 ]; then cat "$2"; else p=$(echo "${3##* }" | cut -d. -f1-2).; grep -F "> $p" "$2"; fi; exit 0'
stub stat 'echo "${OWNER:-root}"'
stub sudo '[ "$1" = -n ] && exit "${TICKET:-1}"; "$@"'

# Two daemons' utuns carry their networks, 10.1 and 10.4. While on, the floor of 10.2 is a reject
# on lo0, and ikeward's grant lies over it by its halves on utun9. The floor of 10.3 has no grant
# over it, and the grant of 10.5 no floor under it.
printf 'tier=direct\ninterface=utun5\nyielded=\n' >"$tmp/run/ws-tunnel.lab.state"
printf 'tier=none\ninterface=utun6\n' >"$tmp/run/ws-tunnel.edge.state"
printf '%s\n' '10.1.0.0/16 utun5' '10.4.0.0/16 utun6' '10.2.0.0/16 lo0 REJECT' '10.2.0.0/17 utun9' \
    '10.2.128.0/17 utun9' '10.3.0.0/16 lo0 REJECT' '10.5.0.0/16 utun9' >"$tmp/routes"
export ROUTES=$tmp/routes
expect "a network on a daemon's utun" ok inside ikeward.sh routed_by_daemon 10.1.0.0/16
expect "a network on another daemon's utun" ok inside ikeward.sh routed_by_daemon 10.4.0.0/16
expect "a network on ikeward's utun, for a daemon" fail inside ikeward.sh routed_by_daemon 10.2.0.0/16
expect "a network with no route, for a daemon" fail inside ikeward.sh routed_by_daemon 10.9.0.0/16
expect "a floor under ikeward's halves" ok inside ikeward.sh routed_by_ikeward 10.2.0.0/16
expect "a network on a daemon's utun, for ikeward" fail inside ikeward.sh routed_by_ikeward 10.1.0.0/16
expect "a floor with no grant over it, for ikeward" fail inside ikeward.sh routed_by_ikeward 10.3.0.0/16
expect "a floor that ikeward's halves lie over" ok inside ikeward.sh floor_stands 10.2.0.0/16
expect "a grant with no floor under it" fail inside ikeward.sh floor_stands 10.5.0.0/16
expect "a half of a floor, read as a floor" fail inside ikeward.sh floor_stands 10.2.0.0/17
expect "a network inside a floor, read as one" fail inside ikeward.sh floor_stands 10.3.0.0/24

# Trial 11: before on, while on, and the capture. While on, the server's tunnel is up, so status
# exits 1 with the guard's warning: alone, beside another, or while ikeward is failing.
printf 'ikeward: on\nguard: lab refuses: lab may answer\nwarning: lab answers by its lan path while ikeward is on: run ws macos ikeward off\n' >"$tmp/st-on"
{ cat "$tmp/st-on" && echo 'warning: ikeward is on, and the tunnel daemon of edge yields none of its networks'; } >"$tmp/st-more"
sed 's/^ikeward: on$/ikeward: failing, as its status exits 1/; s/ is on:/ is failing:/' "$tmp/st-on" >"$tmp/st-failing"
printf 'ikeward: on\nguard: lab passes: no path\n' >"$tmp/st-quiet"
: >"$tmp/run/ws-tunnel.yield"
ST=5 expect "a switch that waits for on" ok nofail ikeward.sh check11 daemon 10.1.0.0/16 10.4.0.0/16
ST=0 expect "ikeward on, before the switch" fail nofail ikeward.sh check11 daemon 10.1.0.0/16
ST=5 expect "a network that a daemon does not route" fail nofail ikeward.sh check11 daemon 10.2.0.0/16
printf '10.2.0.0/16\n' >"$tmp/run/ws-tunnel.yield"
ST=5 expect "a yield that stands before on" fail nofail ikeward.sh check11 daemon 10.1.0.0/16
export ST_OUT=$tmp/st-on
ST=1 expect "a switch that is on beside the up tunnel" ok nofail ikeward.sh check11 on 10.2.0.0/16
ST_OUT=$tmp/st-quiet ST=0 expect "a status with no warning of the tunnel" fail nofail ikeward.sh check11 on 10.2.0.0/16
ST_OUT=$tmp/st-more ST=1 expect "a warning beside the guard's" fail nofail ikeward.sh check11 on 10.2.0.0/16
ST_OUT=$tmp/st-failing ST=1 expect "a switch that fails, read as on" fail nofail ikeward.sh check11 on 10.2.0.0/16
ST_OUT=/dev/null ST=5 expect "a switch that is off, read as on" fail nofail ikeward.sh check11 on 10.2.0.0/16
ST=1 expect "a yield that lacks a network" fail nofail ikeward.sh check11 on 10.2.0.0/16 10.5.0.0/16
ST=1 expect "a network that stays on a daemon's utun" fail nofail ikeward.sh check11 on 10.1.0.0/16
printf '%s\n' 10.2.0.0/16 10.3.0.0/16 10.5.0.0/16 >"$tmp/run/ws-tunnel.yield"
ST=1 expect "a floor with no grant over it, while on" fail nofail ikeward.sh check11 on 10.3.0.0/16
ST=1 expect "a grant with no floor under it, while on" fail nofail ikeward.sh check11 on 10.5.0.0/16
unset ST_OUT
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
ST_OUT=$tmp/st-on ST=1 expect "a status that warns, naming off" ok nofail ikeward.sh check13
ST_OUT=$tmp/st-quiet ST=1 expect "a status that exits 1 with no warning" fail nofail ikeward.sh check13
ST_OUT=$tmp/st-on ST=0 expect "a warning with status 0" fail nofail ikeward.sh check13
# Down waits for lab's tier, which the guard's line names, to read none. sleep stands in for the
# daemon: it leaves the tier, then drops it.
stub sleep 'exit 0'
ST_OUT=$tmp/st-quiet ST=0 expect "a tier that stays after the server went" fail nofail ikeward.sh check13 down
printf 'ikeward: on\nguard: not read: no server holds the keys\n' >"$tmp/st-unread"
ST_OUT=$tmp/st-unread ST=0 expect "a guard that names no server" fail nofail ikeward.sh check13 down
stub sleep 'printf "tier=none\ninterface=utun5\n" >"$WS_RUN/ws-tunnel.lab.state"'
ST_OUT=$tmp/st-quiet ST=0 expect "a status that passes once the tier is none" ok nofail ikeward.sh check13 down
ST_OUT=$tmp/st-on ST=1 expect "a status that still warns after the server went" fail nofail ikeward.sh check13 down

# Trial 14: after a reboot, then after off. The names' files are the resolver's, one of ikeward's.
rm "$tmp/run/ws-tunnel.yield"
printf 'nameserver 1.1.1.1\n' >"$tmp/resolver/other"
ST=5 expect "a Mac booted off the VPN" ok nofail ikeward.sh check14 booted 10.1.0.0/16
printf '# ikeward\nnameserver 10.9.0.1\n' >"$tmp/resolver/corp"
ST=1 expect "a Mac booted with names' files and no job" ok nofail ikeward.sh check14 booted 10.1.0.0/16
ST=5 expect "names' files that status reads as off" fail nofail ikeward.sh check14 booted 10.1.0.0/16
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
export ST_OUT=$tmp/st-on
ST=1 expect "a setup run that changes nothing while on" ok nofail ikeward.sh check16
ST=1 TICKET=0 expect "a setup run that left a ticket of sudo" fail nofail ikeward.sh check16
ST=1 PLAN=2 expect "a plan that differs while on" fail nofail ikeward.sh check16
ST_OUT=$tmp/st-quiet ST=0 expect "a status with no warning of the tunnel" fail nofail ikeward.sh check16
ST_OUT=/dev/null ST=5 expect "a run that ended ikeward" fail nofail ikeward.sh check16
rm "$tmp/run/ws-tunnel.yield"
ST=1 expect "a yield that is gone after the run" fail nofail ikeward.sh check16
unset ST_OUT

stub sudo '"$@"'
rm "$tmp/bin/route" "$tmp/bin/tcpdump" "$tmp/bin/stat" "$tmp/bin/sleep"
unset WS_RUN WS_RESOLVER ROUTES
