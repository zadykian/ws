# shellcheck shell=bash
# The cases of vpn.sh's functions. checks-test.sh sources the file, with its temp dir, its stand-ins
# and expect, so that each file stays under the size cap.
# shellcheck disable=SC2016 # each stand-in's body expands its variables when it runs, not here
# shellcheck disable=SC2154 # tmp and dir are checks-test.sh's, which sources the file

export WS_VPN_FILES=$tmp/ws-vpn

# ws prints the file ST_OUT and exits ST for status, and exits PLAN for the rest. scutil prints
# DNS_OUT for --dns.
stub ws 'case "$*" in "macos vpn status") cat "${ST_OUT:-/dev/null}"; exit "${ST:-0}" ;; *) exit "${PLAN:-0}" ;; esac'
stub scutil '[ "$1" = --dns ] && cat "${DNS_OUT:-/dev/null}"; exit 0'
stub profiles 'exit 0'
stub sudo '[ "$1" = -n ] && exit "${TICKET:-1}"; "$@"'

printf 'the VPN "ws VPN": on\nConnected\n' >"$tmp/st-on"
printf 'the VPN "ws VPN": off\nDisconnected\n' >"$tmp/st-off"
printf 'no VPN profile of ws stands: run ws macos vpn install\n' >"$tmp/st-none"
printf 'resolver #8\n  domain   : corp.test\n  nameserver[0] : 10.20.0.53\n' >"$tmp/dns-on"
printf 'resolver #1\n  nameserver[0] : 1.1.1.1\n' >"$tmp/dns-off"

# Trial 12: install leaves no file, and the profile stands off.
ST_OUT=$tmp/st-off ST=5 expect "an install that leaves no file" ok nofail vpn.sh check12
mkdir "$tmp/ws-vpn"
ST_OUT=$tmp/st-off ST=5 expect "the profile's directory left" fail nofail vpn.sh check12
rmdir "$tmp/ws-vpn"
ST_OUT=$tmp/st-none ST=5 expect "an install with no profile after it" fail nofail vpn.sh check12
ST_OUT=$tmp/st-none ST=5 expect "a refused install under WS_VPN: false" ok nofail vpn.sh check12 off
ST_OUT=$tmp/st-off ST=5 expect "a profile under WS_VPN: false" fail nofail vpn.sh check12 off
mkdir "$tmp/ws-vpn"
ST_OUT=$tmp/st-none ST=5 expect "a refused install that left its directory" fail nofail vpn.sh check12 off
rmdir "$tmp/ws-vpn"

# Trial 13: on and off, by the resolver of the profile's domain.
ST_OUT=$tmp/st-on ST=0 DNS_OUT=$tmp/dns-on expect "a VPN on with its resolver" ok nofail vpn.sh check13 on corp.test
ST_OUT=$tmp/st-on ST=0 DNS_OUT=$tmp/dns-off expect "a VPN on with no resolver" fail nofail vpn.sh check13 on corp.test
ST_OUT=$tmp/st-on ST=0 DNS_OUT=$tmp/dns-on expect "a domain that only ends alike" fail nofail vpn.sh check13 on test
ST_OUT=$tmp/st-off ST=5 DNS_OUT=$tmp/dns-off expect "a VPN off with no resolver" ok nofail vpn.sh check13 off corp.test
ST_OUT=$tmp/st-off ST=5 DNS_OUT=$tmp/dns-on expect "a resolver left after off" fail nofail vpn.sh check13 off corp.test
expect "a call of trial 13 with no domain" fail inside vpn.sh check13 on

# Trial 14: setup's run while on, with the plan at 0 and no ticket of sudo.
export ST_OUT=$tmp/st-on
ST=0 expect "a setup run that changes nothing while on" ok nofail vpn.sh check14
ST=0 TICKET=0 expect "a setup run that left a ticket of sudo" fail nofail vpn.sh check14
ST=0 PLAN=2 expect "a plan that differs while on" fail nofail vpn.sh check14
ST=1 expect "a status that fails while on" fail nofail vpn.sh check14
ST_OUT=$tmp/st-off ST=5 expect "a run that turned the VPN off" fail nofail vpn.sh check14
unset ST_OUT

stub sudo '"$@"'
rm "$tmp/bin/scutil" "$tmp/bin/profiles"
unset WS_VPN_FILES
