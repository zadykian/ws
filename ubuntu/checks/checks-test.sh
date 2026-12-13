#!/bin/bash
# Tries the functions of host.sh, guests.sh and guest.sh, and lan.sh whole, against the stand-ins
# for the tools they call that stand-ins.sh writes. CI's lint job runs it. The scripts themselves
# run on the real machine alone.
set -uo pipefail

here=$(cd "$(dirname "$0")" && pwd)
dir=${CHECKS_DIR:-$here}
tmp=$(mktemp -d)
mkdir "$tmp/bin"
"$here/stand-ins.sh" "$tmp/bin" || exit 1
pid=
trap '[ -z "$pid" ] || kill "$pid" 2>/dev/null; rm -rf "$tmp"' EXIT
export PATH="$tmp/bin:$PATH"
failed=0

# expect NAME WANT COMMAND... runs the command. WANT is ok for an exit status of 0, else fail.
expect() {
    local name=$1 want=$2 got=ok
    shift 2
    "$@" >"$tmp/out" 2>&1 || got=fail
    if [ "$got" != "$want" ]; then
        echo "checks-test: $name: wanted $want, got $got" >&2
        sed 's/^/    /' "$tmp/out" >&2
        failed=1
    fi
}

# Each case sources the script, which runs nothing then, in a shell of its own.
host() { (
    # shellcheck disable=SC1091 # the path is the test's variable
    . "$dir/host.sh"
    "$@"
); }
guest_side() { (
    # shellcheck disable=SC1091 # the path is the test's variable
    . "$dir/guests.sh"
    "$@"
); }
guest() { (
    # shellcheck disable=SC1091 # the path is the test's variable
    . "$dir/guest.sh"
    "$@"
); }
host_secrets() { (
    # shellcheck disable=SC1091 # the path is the test's variable
    . "$dir/host-secrets.sh"
    "$@"
); }
reach() { (
    # shellcheck disable=SC1091 # the path is the test's variable
    . "$dir/reach.sh"
    "$@"
); }
forks() { (
    # shellcheck disable=SC1091 # the path is the test's variable
    . "$dir/forks.sh"
    ws=$tmp/bin/ws
    "$@"
); }
life() { (
    # shellcheck disable=SC1091 # the path is the test's variable
    . "$dir/forks-life.sh"
    ws=$tmp/bin/ws
    # shellcheck disable=SC2034 # the sourced script reads state
    state=$tmp/state
    # shellcheck disable=SC2329 # the sourced script calls it
    host_sha() { echo abc; }
    "$@"
); }
pressure() { (
    # shellcheck disable=SC1091 # the path is the test's variable
    . "$dir/pressure.sh"
    "$@"
); }
mirrors() { (
    # shellcheck disable=SC1091 # the path is the test's variable
    . "$dir/mirrors.sh"
    ws=$tmp/bin/ws
    "$@"
); }

# ufw's added rules: the roles' own, then a rule of no role's.
cat >"$tmp/ufw-added" <<'UFW'
Added user rules (see 'ufw status' for running firewall):
ufw allow 22/tcp
ufw allow 41641/udp comment 'mise:tailscale'
ufw allow in on tailscale0 to 10.99.2.1 port 53 comment 'names: DNS from the tailnet'
ufw allow in on tailscale0 to 10.99.2.1 port 443 proto tcp comment 'caddy: HTTPS from the tailnet'
ufw route allow in on tailscale0 out on incusbr0
ufw route allow in on incusbr0 out on incusbr0
UFW
{ cat "$tmp/ufw-added" && echo "ufw route allow in on tailscale1 out on incusbr0"; } >"$tmp/ufw-ts"
{ cat "$tmp/ufw-added" && echo "ufw route allow in on tailscale0 out on ikeward0"; } >"$tmp/ufw-out"
{ cat "$tmp/ufw-added" && echo "ufw allow 51820/udp"; } >"$tmp/ufw-udp"
{ cat "$tmp/ufw-added" && echo "ufw allow in on incusbr0 to 10.99.2.1 port 53"; } >"$tmp/ufw-dns"
{ cat "$tmp/ufw-added" && echo "ufw allow in on incusbr0 to 10.99.2.1 port 443 proto tcp"; } >"$tmp/ufw-https"
export IP_STATE=$tmp/ip
UFW_STATUS=$tmp/ufw-added expect "the rules that the roles open" ok host stray_rules
UFW_STATUS=$tmp/ufw-ts expect "a route in on tailscale1" fail host stray_rules
UFW_STATUS=$tmp/ufw-out expect "a route from tailscale0 out ikeward0" fail host stray_rules
UFW_STATUS=$tmp/ufw-udp expect "a UDP port beside Tailscale's" fail host stray_rules
UFW_STATUS=$tmp/ufw-dns expect "DNS in from the bridge" fail host stray_rules
UFW_STATUS=$tmp/ufw-https expect "HTTPS in from the bridge" fail host stray_rules

cat >"$tmp/ss-host" <<'SS'
udp   UNCONN 0      0             127.0.0.54:53           0.0.0.0:*
udp   UNCONN 0      0          127.0.0.53%lo:53           0.0.0.0:*
udp   UNCONN 0      0             10.100.0.1:53           0.0.0.0:*
udp   UNCONN 0      0       0.0.0.0%incusbr0:67           0.0.0.0:*
udp   UNCONN 0      0    192.168.1.10%enp5s0:68           0.0.0.0:*
udp   UNCONN 0      0                0.0.0.0:41641        0.0.0.0:*
udp   UNCONN 0      0                   [::]:41641           [::]:*
tcp   LISTEN 0      4096          127.0.0.54:53           0.0.0.0:*
tcp   LISTEN 0      4096       127.0.0.53%lo:53           0.0.0.0:*
tcp   LISTEN 0      32            10.100.0.1:53           0.0.0.0:*
tcp   LISTEN 0      4096             0.0.0.0:22           0.0.0.0:*
tcp   LISTEN 0      4096                [::]:22              [::]:*
SS
{ cat "$tmp/ss-host" && echo "udp   UNCONN 0      0                0.0.0.0:5353         0.0.0.0:*"; } >"$tmp/ss-mdns"
{ cat "$tmp/ss-host" && echo "udp   UNCONN 0      0                0.0.0.0:51820        0.0.0.0:*"; } >"$tmp/ss-udp"
{ cat "$tmp/ss-host" && echo "tcp   LISTEN 0      4096             0.0.0.0:41641        0.0.0.0:*"; } >"$tmp/ss-ts-tcp"
# avahi's UDP sockets on mDNS's port, one a family, list with their process.
avahi_socket() { printf '%s %s 0      0 %26s %20s users:(("avahi-daemon",pid=612,fd=%s))\n' "$@"; }
{
    cat "$tmp/ss-host"
    avahi_socket udp UNCONN 0.0.0.0:5353 0.0.0.0:* 12
    avahi_socket udp UNCONN "[::]:5353" "[::]:*" 13
} >"$tmp/ss-avahi"
{ cat "$tmp/ss-avahi" && avahi_socket udp UNCONN 0.0.0.0:41234 0.0.0.0:* 14; } >"$tmp/ss-avahi-ephemeral"
{ cat "$tmp/ss-host" && avahi_socket tcp LISTEN 0.0.0.0:5353 0.0.0.0:* 12; } >"$tmp/ss-avahi-tcp"
# listens prints what listens on every address beyond SSH, DHCP, Tailscale and avahi, and fails on
# any.
listens() {
    local out
    out=$(public_listeners)
    printf '%s\n' "$out"
    [ -z "$out" ]
}
SS_LISTING=$tmp/ss-host expect "Tailscale's UDP port listens on every address" ok host listens
SS_LISTING=$tmp/ss-avahi expect "avahi's UDP sockets listen on every address" ok host listens
SS_LISTING=$tmp/ss-mdns expect "mDNS's port with no process of avahi's" fail host listens
SS_LISTING=$tmp/ss-udp expect "a UDP port of another number" fail host listens
SS_LISTING=$tmp/ss-avahi-ephemeral expect "an avahi socket beyond mDNS's port" fail host listens
SS_LISTING=$tmp/ss-avahi-tcp expect "a TCP socket of avahi" fail host listens
SS_LISTING=$tmp/ss-ts-tcp expect "TCP on Tailscale's port" fail host listens

# Another guest's address drops, or passes and draws the reply.
mkdir "$IP_STATE"
SOURCES=closed expect "a table of sources that drops another guest's address" ok guest spoofed_addr 10.100.0.11
rm -f "$IP_STATE"/*
SOURCES=open expect "a table that passes another guest's address" fail guest spoofed_addr 10.100.0.11
[ ! -e "$IP_STATE/added" ] || {
    echo "checks-test: spoofed_addr left 10.100.0.11 on eth0" >&2
    failed=1
}
rm -f "$IP_STATE"/*

# lan runs lan.sh whole, against the host 192.168.1.10. It fails where the script leaves a route
# it added, or removes one it found.
lan() {
    local before=no after=no
    [ ! -e "$IP_STATE/route-10.100.0.10" ] || before=yes
    sh "$dir/lan.sh" 192.168.1.10 10.100.0.10 || return 1
    [ ! -e "$IP_STATE/route-10.100.0.10" ] || after=yes
    [ "$before" = "$after" ] || echo "the route to the guest was there $before, and $after after"
    [ "$before" = "$after" ]
}
expect "a guest that answers nothing through the host" ok lan
SUDO=no expect "a route that sudo cannot add" fail lan
echo 192.168.1.10 >"$IP_STATE/route-10.100.0.10"
expect "a route through the host that was there" ok lan
rm -f "$IP_STATE"/*

# ws-fans' cgroup holds a process named nvidia-smi, or not.
"$tmp/bin/nvidia-smi" &
pid=$!
mkdir -p "$tmp/cg/ws-fans.slice/ws-fans.service"
export CGROUP_ROOT=$tmp/cg
: >"$tmp/cg/ws-fans.slice/ws-fans.service/cgroup.procs"
expect "ws-fans runs no nvidia-smi" fail host fans_nvidia
echo "$pid" >"$tmp/cg/ws-fans.slice/ws-fans.service/cgroup.procs"
expect "ws-fans runs an nvidia-smi" ok host fans_nvidia
echo "$$" >"$tmp/cg/ws-fans.slice/ws-fans.service/cgroup.procs"
expect "ws-fans runs another program" fail host fans_nvidia

# The journal holds ws-fans' lines of an earlier run and of this one.
earlier=0a1b2c3d4e5f60718293a4b5c6d7e8f9
this=5f0c3e7a9d2b4c1e8f6a0b3d7c9e2f41
nvml="no NVML: Failed to initialize NVML: Driver/library version mismatch"
{
    printf '%s\t%s\n' "$earlier" "3 fans, every 2 s" "$earlier" "gpu: $nvml"
    printf '%s\t%s\n' "$this" "3 fans, every 2 s" "$this" "gpu: no reading of GPU 0 in 10s"
    printf '%s\t%s\n' "$this" "GPU Fans: no reading of GPU 0 in 10s; the fan goes back to the board's curve"
    printf '%s\t%s\n' "$this" "gpu: back" "$this" "GPU Fans: back"
} >"$tmp/journal-back"
{
    printf '%s\t%s\n' "$this" "3 fans, every 2 s" "$this" "gpu: $nvml"
    printf '%s\t%s\n' "$this" "GPU Fans: $nvml; the fan goes back to the board's curve"
} >"$tmp/journal-nvml"
printf '%s\t%s\n' "$this" "3 fans, every 2 s" "$this" "gpu: no NVML: nvidia-smi ended" >"$tmp/journal-ended"
printf '%s\t%s\n' "$earlier" "3 fans, every 2 s" >"$tmp/journal-none"
JOURNAL=$tmp/journal-back expect "ws-fans' problems of this run, each back" ok host fans_problems
JOURNAL=$tmp/journal-nvml expect "ws-fans with no NVML" fail host fans_problems
JOURNAL=$tmp/journal-ended expect "ws-fans whose nvidia-smi ended" fail host fans_problems
JOURNAL=$tmp/journal-none expect "a journal with no line of this run" fail host fans_problems

expect "a guest with no ikeward" ok host no_ikeward g1
HELD=0 expect "a guest that holds ikeward" fail host no_ikeward g1
REACH=1 expect "a guest that runs no command" fail host no_ikeward g1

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
# no_guest runs a script's checks where ws lists no guest: it fails by that line alone, before any
# check, as a loop over no guest passes.
no_guest() {
    local out
    # shellcheck disable=SC2034 # guests uses it
    ws=$tmp/bin/ws
    out=$(main "$@") && return 1
    [ "$out" = 'FAIL a guest is listed: the host lists none, or its list failed' ]
}
expect "a host that lists no guest" ok guest_side no_guest 1
expect "the same on host.sh" ok host no_guest 5
expect "the same on host-secrets.sh" ok host_secrets no_guest 15
expect "the same on reach.sh" ok reach no_guest 16
expect "a guest whose mise lists no fnox" ok guest_side no_fnox g1
TOOLS='fnox 1.9.0' expect "a guest whose mise lists fnox" fail guest_side no_fnox g1
MISE=1 expect "a guest whose mise fails" fail guest_side no_fnox g1

# The cases of host-secrets.sh, held.sh and scan.sh.
# shellcheck source=ubuntu/checks/host-secrets-cases.sh
. "$here/host-secrets-cases.sh"

# The VPN's guest is the one whose values hold WS_IKEWARD_VIA_HOST: true.
mkdir -p "$tmp/guests/lab" "$tmp/guests/build"
printf 'WS_IKEWARD_VIA_HOST: true\n' >"$tmp/guests/lab/values.yml"
printf 'WS_IKEWARD_VIA_HOST: false\n' >"$tmp/guests/build/values.yml"
vpn_guest() { [ "$(private_guest "$tmp/guests")" = lab ]; }
expect "the VPN's guest is lab alone" ok reach vpn_guest
printf 'WS_IKEWARD_VIA_HOST: True # the VPN\n' >"$tmp/guests/lab/values.yml"
expect "the VPN's guest, as YAML reads a bool" ok reach vpn_guest

# The git proxy's journal: a line a call, and no token's shape.
{
    echo 'guest=lab method="GET" host="api.github.com" path="/user" status=200'
    echo 'guest=lab method="GET" host="release-assets.githubusercontent.com" path="/a" status=200'
    echo 'guest=build method="GET" host="github.com" path="/zadykian/ws.git/info/refs" status=403'
} >"$tmp/reach-log"
expect "a call to the API" ok reach has_call "$tmp/reach-log" lab 'api\.github\.com'
expect "a call to a release's asset" ok reach has_call "$tmp/reach-log" lab '[a-z.-]*githubusercontent\.com'
expect "another guest's call" fail reach has_call "$tmp/reach-log" lab 'github\.com'
expect "a call refused" fail reach has_call "$tmp/reach-log" build 'github\.com'
expect "a journal with no token" ok reach tokenless "$tmp/reach-log"
printf 'guest=lab error="ghp_%s"\n' "$(printf 'x%.0s' $(seq 36))" >>"$tmp/reach-log"
expect "a journal with a token's shape" fail reach tokenless "$tmp/reach-log"

# The cases of pressure.sh: 16 GiB of RAM, whose eighth is 2 GiB and sixteenth 1 GiB.
expect "memory.low at an eighth" ok pressure share 2147483648 16777216 8
expect "memory.low a page under an eighth" ok pressure share 2147479552 16777216 8
expect "memory.low at a quarter" fail pressure share 4294967296 16777216 8
expect "memory.low at a sixteenth" ok pressure share 1073741824 16777216 16
expect "memory.low at an eighth, want a sixteenth" fail pressure share 2147483648 16777216 16
expect "cgroup2 with recursive protection" ok pressure recursive rw,nosuid,nsdelegate,memory_recursiveprot
expect "cgroup2 without it" fail pressure recursive rw,nosuid,nsdelegate
expect "a probe twice as slow and a second" ok pressure kept 200 1400
expect "a probe slower than that" fail pressure kept 200 1401
mkdir -p "$tmp/proc/7" "$tmp/proc/8"
echo -500 >"$tmp/proc/7/oom_score_adj"
echo 0 >"$tmp/proc/8/oom_score_adj"
PROC_ROOT=$tmp/proc expect "daemons at -500" ok pressure scored $'a=7\n/signoz=7'
PROC_ROOT=$tmp/proc expect "a daemon at a guest's 0" fail pressure scored $'a=7\nb=8'
PROC_ROOT=$tmp/proc expect "a daemon with no process" fail pressure scored 'a=9'
expect "the host's load at ten times the guest's" ok pressure outweighs 9000000 900000
expect "the host's load at the guest's" fail pressure outweighs 5000000 5000000
expect "a daemon at a new PID is lost" ok grep -qx 'b=2' <(pressure lost $'a=1\nb=2' $'a=1\nb=3')
expect "a socket's instance that started meanwhile is no loss" fail grep -q . <(pressure lost $'a=1\nb=2' $'a=1\nb=2\nc=4')

# The cases of forks.sh.
# shellcheck source=ubuntu/checks/forks-cases.sh
. "$here/forks-cases.sh"
# The cases of forks-life.sh, which read the lists and sets of forks.sh's.
# shellcheck source=ubuntu/checks/forks-life-cases.sh
. "$here/forks-life-cases.sh"

[ "$failed" -eq 0 ] || exit 1
echo "checks-test: ok"
