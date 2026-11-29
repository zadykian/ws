#!/bin/bash
# ikeward's commands against a stand-in of /usr/local/sbin/ikeward, as CI has no VPN, no profile and
# no Nano, so no install runs. The stand-in logs each call with the yield it finds, and exits as the
# case tells it. ws's file gets the VPN's keys, whose floor is a network that ws's daemon routes. At
# a yield, the daemon must leave it out, with a reject there, and take it back after. on must refuse
# while ws's daemon has a handshake, pass with --force, yield before ikeward's on, and run off's
# steps where ikeward's on fails. status must warn while on, and uninstall run off's steps before
# ikeward's own. The binary, the keys and the network go back with the case, even on a failure, so
# that 96-converged.sh finds mise's copy.

set -eo pipefail
# shellcheck source=.github/client-conf.sh
. .github/client-conf.sh

bin=/usr/local/sbin/ikeward
conf=/etc/ws/values.yml
net=198.51.100.0/24
yield=/var/run/ws-tunnel.yield
standin=$RUNNER_TEMP/ikeward
fail=0

# error MESSAGE... prints an ::error:: line, and fails the case at its end.
error() {
    echo "::error::$*"
    fail=1
}

sudo test -x "$bin" || {
    echo "::error::$bin is missing, which 59-ikeward.sh checks"
    exit 1
}
[ ! -e /etc/ikeward ] || {
    echo '::error::/etc/ikeward stands, though no case installs a profile'
    exit 1
}
mkdir -p "$standin"
cp "$bin" "$standin/real"
: >"$standin/calls"

# back puts the Mac as the case found it: the yield taken back, the network, the profile's
# directory and the keys gone, and mise's binary in place.
back() {
    [ ! -e "$yield" ] || sudo "$TUNNEL" macos tunnel yield || true
    ws macos tunnel routes --server ws ikeward || true
    sudo rm -rf /etc/ikeward
    sudo install -o root -g wheel -m 0755 "$standin/real" "$bin" || true
    conf_set "$conf" WS_IKEWARD_DNS WS_IKEWARD_DOMAINS WS_IKEWARD_FLOORS || true
}
trap back EXIT

conf_set "$conf" 'WS_IKEWARD_DNS: 198.51.100.53' 'WS_IKEWARD_DOMAINS: ikeward.test' "WS_IKEWARD_FLOORS: $net"
# The stand-in runs as root, by sudo, and appends to the case's log, which is the runner's.
cat >"$standin/ikeward" <<EOF
#!/bin/sh
# ikeward's stand-in, which the client job's case 95 writes. It logs its call with the yield it
# finds, and exits as the case's exit-VERB says, 0 where there is none.
PATH=/usr/bin:/bin
yield=\$(paste -s -d ' ' $yield 2>/dev/null)
printf '%s [%s]\n' "\$*" "\$yield" >>"$standin/calls"
code=\$(cat "$standin/exit-\$1" 2>/dev/null) || code=0
exit "\$code"
EOF
sudo install -o root -g wheel -m 0755 "$standin/ikeward" "$bin"

# told VERB CODE has the stand-in exit CODE on ikeward VERB.
told() { echo "$2" >"$standin/exit-$1"; }

# calls LINE... checks that the stand-in's log holds the LINEs alone, in order, and empties it.
calls() {
    want=$(printf '%s\n' "$@")
    got=$(cat "$standin/calls")
    [ "$got" = "$want" ] || error "ikeward was called as '${got//$'\n'/; }', not as '${want//$'\n'/; }'"
    : >"$standin/calls"
}

# run COMMAND... runs COMMAND with no input and prints what it printed, which out keeps. status
# keeps its exit status.
run() {
    status=0
    out=$("$@" 2>&1 </dev/null) || status=$?
    printf '%s\n' "$out"
}

# tunnel_status prints ws's daemon's status.
tunnel_status() { sudo "$TUNNEL" macos tunnel status --server ws 2>&1 || true; }
# answer prints what route -n get says of the network.
answer() { route -n get -inet "$net" 2>&1 || true; }
routed() { answer | grep -q "interface: $utun\$"; }
rejected() { answer | grep -q 'flags:.*REJECT'; }
yielded() { tunnel_status | grep -qx "yielded to another owner: $net"; }
# shellcheck disable=SC2329 # called through until_ok
shaken() { tunnel_status | grep -Eq '^latest handshake: [0-9]+ s ago$'; }

# until_ok SECONDS COMMAND... polls COMMAND every second.
until_ok() {
    n=$1
    shift
    while ! "$@"; do
        n=$((n - 1))
        [ "$n" -gt 0 ] || return 1
        sleep 1
    done
}

utun=$(tunnel_status | sed -n 's/^interface: //p')
[ -n "$utun" ] || {
    echo "::error::ws's daemon names no utun; its status gives: $(tunnel_status)"
    exit 1
}
ws macos tunnel routes --server ws ikeward "$net"
until_ok 20 routed || error "$net is not routed into the daemon's $utun"

# The yield by hand: a reject in place of the route, then the route again.
sudo "$TUNNEL" macos tunnel yield "$net" || error "ws macos tunnel yield $net failed"
yielded || error "ws macos tunnel status shows no yield of $net: $(tunnel_status)"
rejected || error "no -reject route stands at $net while ws's daemon yields it: $(answer)"
! routed || error "$net is still routed into $utun while ws's daemon yields it"
sudo grep -qF "leaves $net out, as it yields $net to another owner" /var/log/ws-tunnel.ws.log ||
    error "ws's daemon logged no network that it leaves out"
sudo "$TUNNEL" macos tunnel yield || error 'ws macos tunnel yield with no network failed'
! yielded || error "ws macos tunnel status shows the yield after its take-back: $(tunnel_status)"
until_ok 10 routed || error "$net is not routed into $utun again after the take-back: $(answer)"

# The guard reads ws's daemon, which has a handshake, as 94-remove.sh left it.
until_ok 60 shaken || {
    echo "::error::ws's daemon has no handshake in 60 s; its status gives: $(tunnel_status)"
    exit 1
}
tier=$(tunnel_status | sed -n 's/^tier: //p')
told status 5
run ws macos ikeward on
if [ "$status" != 1 ] || ! grep -qF "ws may answer by its $tier path" <<<"$out"; then
    error "ws macos ikeward on exited $status, where the guard's refusal of the $tier path was due"
fi
calls 'status []'
[ ! -e "$yield" ] || error 'ws macos ikeward on yielded, though the guard refused'

run ws macos ikeward on --force
[ "$status" = 0 ] || error "ws macos ikeward on --force exited $status"
calls 'status []' "on [$net]"
yielded || error "ws's daemon took no yield of $net while ikeward is on: $(tunnel_status)"
rejected || error "no -reject route stands at $net while ikeward is on: $(answer)"

told status 0
run ws macos ikeward status
if [ "$status" != 1 ] || ! grep -qx 'ikeward: on' <<<"$out" || ! grep -qx "yield: ws $net" <<<"$out" ||
    ! grep -qF "warning: ws answers by its $tier path while ikeward is on" <<<"$out"; then
    error "ws macos ikeward status exited $status, where 1 and the warning of ws's $tier path were due"
fi
calls "status [$net]"

run ws macos ikeward off
[ "$status" = 0 ] || error "ws macos ikeward off exited $status"
calls "off --keep-floors [$net]" 'off []'
until_ok 10 routed || error "$net is not routed into $utun after off: $(answer)"
told status 5
run ws macos ikeward status
if [ "$status" != 5 ] || ! grep -qx 'ikeward: off' <<<"$out" || ! grep -qx 'yield: none' <<<"$out" ||
    grep -q '^warning:' <<<"$out"; then
    error "ws macos ikeward status exited $status after off, where 5, no yield and no warning were due"
fi
calls 'status []'

# ikeward's on fails: off's steps run, in their order, and the network is routed again.
told on 1
run ws macos ikeward on --force
if [ "$status" != 1 ] || ! grep -qF 'ikeward on: ' <<<"$out"; then
    error "ws macos ikeward on --force exited $status over a failing on, where 1 and its error were due"
fi
calls 'status []' "on [$net]" "off --keep-floors [$net]" 'off []'
[ ! -e "$yield" ] || error "the yield stands after a failed on"
until_ok 10 routed || error "$net is not routed into $utun after a failed on: $(answer)"
told on 0

run ws macos ikeward uninstall
if [ "$status" != 0 ] || ! grep -qF 'ikeward holds no profile' <<<"$out"; then
    error "ws macos ikeward uninstall exited $status with no /etc/ikeward, where 0 and no change were due"
fi
calls
sudo mkdir /etc/ikeward
run ws macos ikeward uninstall
[ "$status" = 0 ] || error "ws macos ikeward uninstall exited $status"
calls 'off --keep-floors []' 'off []' 'uninstall []'

trap - EXIT
back
cmp -s "$standin/real" "$bin" || error "$bin is not mise's copy again"
owner=$(stat -f '%Su:%Sg %Lp' "$bin")
[ "$owner" = "root:wheel 755" ] || error "$bin is $owner again, not root:wheel 755"
until_ok 20 eval '! routed' || error "$net is still routed into $utun"
! conf_print "$conf" | grep -q '^WS_IKEWARD_' || error "ws's file keeps the VPN's keys"
exit "$fail"
