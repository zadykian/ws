#!/bin/bash
# ikeward's commands against a stand-in of /usr/local/sbin/ikeward, as CI has no VPN, no profile and
# no Nano, so no install runs. The stand-in logs each call and exits as the case tells it. ws's file
# gets the VPN's keys. on must refuse while ws's daemon has a handshake, pass with --force, and run
# off where ikeward's on fails. status must warn while on, and uninstall run off before ikeward's
# own. The binary and the keys go back with the case, even on a
# failure, so that 96-converged.sh finds mise's copy.

set -eo pipefail
# shellcheck source=.github/client-conf.sh
. .github/client-conf.sh

bin=/usr/local/sbin/ikeward
conf=/etc/ws
net=198.51.100.0/24
standin=$RUNNER_TEMP/ikeward
fail=0

# error MESSAGE... prints an ::error:: line, and fails the case at its end.
error() {
    echo "::error::$*"
    fail=1
}

sudo test -x "$bin" || {
    echo "::error::$bin is missing, which 61-ikeward.sh checks"
    exit 1
}
[ ! -e /etc/ikeward ] || {
    echo '::error::/etc/ikeward stands, though no case installs a profile'
    exit 1
}
mkdir -p "$standin"
cp "$bin" "$standin/real"
: >"$standin/calls"

# back puts the Mac as the case found it: the profile's directory and the keys gone, and mise's
# binary in place.
back() {
    sudo rm -rf /etc/ikeward
    sudo install -o root -g wheel -m 0755 "$standin/real" "$bin" || true
    conf_set "$conf" WS_IKEWARD_DNS WS_IKEWARD_DOMAINS WS_IKEWARD_FLOORS || true
}
trap back EXIT

conf_set "$conf" 'WS_IKEWARD_DNS: 198.51.100.53' 'WS_IKEWARD_DOMAINS: ikeward.test' "WS_IKEWARD_FLOORS: $net"
# The stand-in runs as root, by sudo, and appends to the case's log, which is the runner's.
cat >"$standin/ikeward" <<EOF
#!/bin/sh
# ikeward's stand-in, which the client job's case 95 writes. It logs its call, and exits as the
# case's exit-VERB says, 0 where there is none.
PATH=/usr/bin:/bin
printf '%s\n' "\$*" >>"$standin/calls"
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
calls status

run ws macos ikeward on --force
[ "$status" = 0 ] || error "ws macos ikeward on --force exited $status"
calls status on

told status 0
run ws macos ikeward status
if [ "$status" != 1 ] || ! grep -qx 'ikeward: on' <<<"$out" ||
    ! grep -qF "warning: ws answers by its $tier path while ikeward is on" <<<"$out"; then
    error "ws macos ikeward status exited $status, where 1 and the warning of ws's $tier path were due"
fi
calls status

run ws macos ikeward off
[ "$status" = 0 ] || error "ws macos ikeward off exited $status"
calls off
told status 5
run ws macos ikeward status
if [ "$status" != 5 ] || ! grep -qx 'ikeward: off' <<<"$out" || grep -q '^warning:' <<<"$out"; then
    error "ws macos ikeward status exited $status after off, where 5 and no warning were due"
fi
calls status

# ikeward's on fails: off runs.
told on 1
run ws macos ikeward on --force
if [ "$status" != 1 ] || ! grep -qF 'ikeward on: ' <<<"$out"; then
    error "ws macos ikeward on --force exited $status over a failing on, where 1 and its error were due"
fi
calls status on off
told on 0

run ws macos ikeward uninstall
if [ "$status" != 0 ] || ! grep -qF 'ikeward holds no profile' <<<"$out"; then
    error "ws macos ikeward uninstall exited $status with no /etc/ikeward, where 0 and no change were due"
fi
calls
sudo mkdir /etc/ikeward
run ws macos ikeward uninstall
[ "$status" = 0 ] || error "ws macos ikeward uninstall exited $status"
calls off uninstall

trap - EXIT
back
cmp -s "$standin/real" "$bin" || error "$bin is not mise's copy again"
owner=$(stat -f '%Su:%Sg %Lp' "$bin")
[ "$owner" = "root:wheel 755" ] || error "$bin is $owner again, not root:wheel 755"
! conf_print "$conf" | grep -q '^WS_IKEWARD_' || error "ws's file keeps the VPN's keys"
exit "$fail"
