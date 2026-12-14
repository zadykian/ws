#!/bin/bash
# The host job's cases on the host, as root (.github/workflows/README.md#the-host-job). Its ws is
# .tools/install-build's, in /usr/local/bin, and its tree is /opt/ws. A must case fails the job,
# and a try case, which waits on a service outside the runner, warns alone (case-checks.sh).
set -euo pipefail

image=alpine:3.24.3@sha256:be2656061b536c1883c4034790e21d0a09c5aaaf51968b89368a3c0371ea2c9a
# The runner's sudo keeps its environment, and its /etc/environment names its own directories, which
# would send root's settings to the runner's home. Its apt takes a variant that no machine has.
unset XDG_CONFIG_HOME
sed -i '/^XDG_/d' /etc/environment
echo '#clear APT::Architecture-Variants;' >>/etc/apt/apt.conf
export HOME=/root DEBIAN_FRONTEND=noninteractive

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

# The image's Docker and its sources are not ws's: ws installs its own. The purge leaves docker0.
# apt refuses one repository signed by two keys, and mise adds each with its own key. So the
# image's sources of Docker and of the git-core PPA go. The image put plugins in Docker's directory
# past dpkg, which would keep the directory on the purge and warn.
rm -rf /usr/libexec/docker/cli-plugins
apt-get purge -y docker-ce docker-ce-cli containerd.io
rm -rf /etc/docker /var/lib/docker /var/lib/containerd
for f in /etc/apt/sources.list.d/*; do
    if [ -f "$f" ] && grep -q -e download.docker.com -e git-core/ppa "$f"; then rm -f "$f"; fi
done
apt-get update

# Root logs in by key, as the installer's host does, so the lockout guard passes. The key stands
# for the Mac's, which alone logs in to a host.
keys=$(mktemp -d)
ssh-keygen -q -t ed25519 -N '' -f "$keys/key"
install -d -m 700 /root/.ssh
install -m 600 "$keys/key.pub" /root/.ssh/authorized_keys

# Incus's pool is a sparse file on a loop device, as the runner has no spare partition. ZFS makes the
# pool on the device itself, which ws's values name as a host's installer leaves a partition. The
# default shares of it reserve 60%, and main's disk, 25%, comes to about 24 GiB. The rest holds the
# snapshot of main that its Docker case takes.
pool_file=/mnt/ws-pool.img
truncate -s 96G "$pool_file"
loop=$(losetup --find --show "$pool_file")
# zram's device is small, as a trial swaps little, and waagent's swap file goes for it. ClickHouse's
# volume takes 2 GiB of the runner's root at once, as on a host, and an hour of telemetry fits in it.
install -d -m 755 /etc/ws
mac_key=$(ssh-keygen -lf "$keys/key.pub" | cut -d ' ' -f 2)
# The default guests, main and review, at their default sizes and addresses: no list names them.
# main's own file is empty, and review holds none, so it takes WS_REVIEW by default.
# WS_FORKS's bounds differ from their defaults, so that a default cannot pass for a value read.
# WS_NOTIFY_API names notify-checks.sh's stand-in for Telegram's Bot API, on the runner's loopback.
# The runner's root holds its image's tools beside the job's, so its floor of free space is 5%.
install -d -m 700 /etc/ws/guests/main
printf '%s\n' --- 'WS_BASE_SWAP_SIZE_MIB: 64' 'WS_SLOT: 2' "WS_INCUS_POOL_SOURCE: $loop" "WS_SECURITY_MAC_KEY_FINGERPRINT: $mac_key" 'WS_SIGNOZ_STORAGE_CAP_GIB: 2' \
    'WS_FORKS: {running: 4, total: 16, depth: 2, idle: 30m, keep: 1d}' 'WS_FORKS_SEMAPHORES: {ci1: 1}' \
    'WS_NOTIFY_API: http://127.0.0.1:18080' 'WS_DISKS_ROOT_FREE_PERCENT: 5' | install -m 600 /dev/stdin /etc/ws/values.yml
install -m 600 /dev/stdin /etc/ws/guests/main/values.yml <<<---

# apt's daily timers, which the image turns off, keep the stamps of their runs at its build. On a
# start, systemd takes a stamp from before the boot as a run missed at the boot, and adds the
# timer's RandomizedDelaySec, which each daemon-reload draws again. The bootstrap starts the timers,
# then reloads systemd for each unit it enables. So a draw soon falls in the past, and
# unattended-upgrade holds dpkg's lock under the bootstrap. A new machine's timers have no stamp
# before their first start, so the stamps go.
apt_units=(apt-daily.timer apt-daily-upgrade.timer apt-daily.service apt-daily-upgrade.service)
# apt_state shows what starts an upgrade: the uptime, the stamps, and apt's timers and services.
apt_state() {
    echo "uptime: $(cut -d' ' -f1 /proc/uptime) s"
    ls -l --time-style=+%FT%T /var/lib/systemd/timers/stamp-apt-daily* /var/lib/apt/periodic || true
    systemctl show -p Id,LastTriggerUSec,NextElapseUSecRealtime \
        -p InactiveExitTimestamp,InactiveEnterTimestamp "${apt_units[@]}"
}
apt_state
rm -fv /var/lib/systemd/timers/stamp-apt-daily{,-upgrade}.timer

# apt_quiet holds where no apt command of the log $1 waited for dpkg's lock, and neither of apt's
# daily services ran. The image keeps them off, so a run is the bootstrap's. systemd's lines since
# $2, in seconds since the epoch, show its reloads and a service's start among them.
apt_quiet() {
    local status=0 unit
    apt_state
    journalctl --no-pager -o short-iso-precise --since "@$2" _PID=1 |
        grep -E 'Reloading finished|apt-daily' || true
    if grep -m 5 -e 'Waiting for cache lock' -e 'Could not get lock' "$1"; then
        status=1
    fi
    for unit in apt-daily.service apt-daily-upgrade.service; do
        if [ "$(systemctl show -P InactiveExitTimestampMonotonic "$unit")" != 0 ]; then
            echo "$unit ran"
            status=1
        fi
    done
    return "$status"
}

# The tree must be root's alone, as setup's guard needs, and /opt and /usr/share too, for mise's.
chown -R 0:0 /opt/ws
chmod -R go-w /opt/ws
chmod go-w /opt /usr/share
check=$(dirname "$0")/warnings-check.sh
setup() { "$check" -- "$(dirname "$0")/bootstrap.sh" --in-place "$@" </dev/null; }
# The host's plan holds each guest's, so a plan of 0 holds main's too. The forced setup of main runs
# its bootstrap a second time, on claude's settings edited by hand, and must leave a plan of 0.
must "the plan before the first run has changes to make" exits 2 setup --plan
log=$(mktemp)
since=$(date +%s)
if ! "$check" -- "$(dirname "$0")/bootstrap.sh" --in-place </dev/null > >(tee "$log") 2>&1; then
    apt_quiet "$log" "$since" || true
    fail "the first setup runs"
fi
echo "ok: the first setup runs"
must "no upgrade ran, and no apt command waited for dpkg's lock" apt_quiet "$log" "$since"
must "the first setup leaves nothing to do" setup --plan
must "the second setup runs" setup
must "the second setup leaves nothing to do" setup --plan
must "the verify's mise reads the units' names alone" bash -c \
    "env WS_UNIT_NAMES_ONLY=1 mise -C /opt/ws/ubuntu/host bootstrap packages status --json | jq -e '.ws.packages | length > 0 and all(.installed_version | startswith(\"unread\"))' >/dev/null"
# A guest's plan sees mise's merge by mise's status alone. Days of 7 and a dropped choice in main's
# claude settings make it due, and the forced setup restores both (internal/claudecfg/README.md).
# shellcheck disable=SC2016 # main's sh expands the script's variables, not this one
must "main's claude settings take a hand's edit" incus exec main -- sh -ec 'f=/root/.claude/settings.json
    edited=$(jq ".cleanupPeriodDays = 7 | del(.theme)" "$f") && printf "%s\n" "$edited" >"$f"'
must "the plan sees main's changed claude settings" exits 2 setup --plan
must "the guest's forced setup runs" "$check" -- /usr/local/bin/ws ubuntu host guests setup main </dev/null
must "the guest's forced setup leaves nothing to do" setup --plan
must "system.slice weighs 1000" grep -qx 1000 /sys/fs/cgroup/system.slice/cpu.weight
must "tailscaled runs at -500" bash -c \
    "p=\$(systemctl show -p MainPID --value tailscaled.service) && grep -qx -- -500 /proc/\$p/oom_score_adj"

"$(dirname "$0")/hardware-checks.sh" "$log"

must "apt reboots the host after an upgrade that asks for it" \
    bash -c "apt-config dump | grep -qF 'Unattended-Upgrade::Automatic-Reboot \"true\";'"

# A crash leaves no core, though root raises its own limit: the pipe to false keeps none, and apport,
# masked, writes none to /var/crash. The same holds in a guest, whose core settings are the host's.
no_core() {
    local dir crashes
    dir=$(mktemp -d)
    crashes=$(ls -A /var/crash 2>/dev/null || true)
    (cd "$dir" && bash -c "ulimit -c unlimited 2>/dev/null; kill -SEGV \$\$") || true
    [ -z "$(ls -A "$dir")" ] && [ "$(ls -A /var/crash 2>/dev/null || true)" = "$crashes" ]
}
must "apport is masked" test "$(systemctl is-enabled apport.service || true)" = masked
must "a crash on the host leaves no core" no_core
must "zram is the one swap" test "$(swapon --show=NAME --noheadings)" = /dev/zram0
must "Fresh loads its config, and a login shell names it the editor" "$(dirname "$0")/fresh-checks.sh"

# For root, sshd takes keys alone, and no command or CA of keys lets another in.
keys_alone() {
    sshd -T -C user=root,host=h,addr=127.0.0.1 |
        grep -cxE 'passwordauthentication no|(authorizedkeyscommand|authorizedprincipalscommand|trustedusercakeys) none' |
        grep -qx 4
}
must "sshd takes keys alone" keys_alone
# A second key of root's, as another device's, fails the lockout guard: the Mac's key alone logs in.
ssh-keygen -q -t ed25519 -N '' -f "$keys/other"
cp /root/.ssh/authorized_keys "$keys/authorized_keys"
cat "$keys/other.pub" >>/root/.ssh/authorized_keys
second=$(mktemp)
must "a second key of root's fails the plan at the lockout guard" bash -c \
    "! /usr/local/bin/ws ubuntu host setup --in-place --plan </dev/null >'$second' 2>&1 && grep -qF 'another fingerprint than $mac_key' '$second'"
install -m 600 "$keys/authorized_keys" /root/.ssh/authorized_keys
must "ufw is on, denying what comes in and allowing what goes out" \
    bash -c "ufw status verbose | grep -E 'Status: active|Default: deny \(incoming\), allow \(outgoing\)' | wc -l | grep -qx 2"
must "ufw lets SSH in" bash -c "ufw status | grep -qE '^22/tcp +ALLOW'"
must "ufw lets Tailscale's UDP port in" bash -c "ufw status | grep -qE '^41641/udp +ALLOW'"
must "tailscaled runs and joins no node, as the runner holds no tailnet's secret" bash -c \
    "systemctl is-active --quiet tailscaled && tailscale status --json | grep -qE '\"BackendState\": \"NeedsLogin\"'"
# ufw's added rules leave out a source of any, so a rule reads `allow in on docker0 to ADDRESS`.
must "ufw lets Docker's networks ask the resolver" \
    bash -c "ufw show added | grep -qF 'ufw allow in on docker0 to 172.17.0.1 port 53'"
must "ufw lets Docker's networks send OTLP to the collector's socket" \
    bash -c "ufw show added | grep -qE 'docker0.*172\.17\.0\.1.*4317'"

must "docker pulls the image" docker pull -q "$image"
must "a container resolves a name through the bridge" docker run --rm "$image" nslookup example.com
must "a container's OTLP reaches the collector on the bridge address" "$(dirname "$0")/otlp-checks.sh" "$image"

# Incus holds the objects that the units made, each by the keys ws declares.
must "Incus's pool is ZFS, on the loop device" \
    bash -c "incus storage show ws | grep -q 'driver: zfs' && incus storage show ws | grep -qF 'volatile.initial_source: $loop'"
must "the bridge is managed, at its default address" \
    bash -c "incus network show incusbr0 | grep -qE 'managed: true' && incus network get incusbr0 ipv4.address | grep -qx 10.100.0.1/24"
"$(dirname "$0")/avahi-checks.sh"
must "the bridge holds no ACL, as each NIC holds its own" bash -c "! incus network show incusbr0 | grep -q security.acls"
must "the profile ws holds no proxy, as each guest holds its own" bash -c "! incus profile show ws | grep -q 'otlp:'"
must "the image of the guests is imported" bash -c "incus image list --format csv | grep -q ws-ubuntu-26.04"
must "the table of sources and its set are loaded" \
    bash -c "nft list table bridge ws_sources | grep -q owned4 && nft list table ip ws_guest_out >/dev/null"
must "ufw lets the guests' DHCP in on the bridge" \
    bash -c "ufw show added | grep -qE 'allow in on incusbr0 .*port 67'"
must "nothing loads br_netfilter" bash -c "! lsmod | grep -q '^br_netfilter'"

# The guest main.
must "the guest is launched and runs" bash -c "incus list main --format csv -c s | grep -qx RUNNING"
must "a crash in the guest leaves no core" incus exec main -- bash -c "$(declare -f no_core); no_core"
must "the guest's root volume holds a quarter of the pool as refquota and refreservation" bash -c "pool=\$(zpool list -Hp -o size ws) &&
    [ \"\$(zfs get -Hp -o value refquota,refreservation ws/containers/main | sort -u)\" = \$((pool * 25 / 100 / 1048576 * 1048576)) ]"
must "the guest takes the profile ws and its NIC's port" \
    bash -c "incus config show main | grep -q -- '- ws' && [ \"\$(incus config device get main eth0 host_name)\" = ws-main ]"
# The profile takes /dev/incus away, and cloud-init still finds its seed. main started after the first
# run's edit of the profile.
must "the guest has no /dev/incus" incus exec main -- test ! -e /dev/incus
must "the guest's cloud-init finishes from its seed" \
    bash -c "timeout 300 incus exec main -- cloud-init status --wait | grep -qx 'status: done'"
must "the guest's addresses are in the table of sources" bash -c "nft list set bridge ws_sources owned4 | grep -qF 10.100.0.10 && nft list set bridge ws_sources owned4 | grep -qF 10.99.2.10"
must "the guest holds its address in the host's slot" "$(dirname "$0")/slot-checks.sh"
# main's ACLs, and what it may reach: the internet, but not the host or Azure's services.
must "main reaches the internet alone" "$(dirname "$0")/egress-checks.sh"
# The guest's proxy to the host's collector runs as the guest's id, the first. It carries an empty
# OTLP export from the guest's socket to the collector's receiver of the guests.
must "the guest holds the first id, and its proxy runs as it" bash -c "[ \"\$(incus config get main user.ws.uid)\" = 900001 ] &&
    [ \"\$(incus config device get main otlp security.uid)\" = 900001 ] && [ \"\$(incus config device get main otlp security.gid)\" = 900001 ]"
must "the guest's forkproxy runs as its id" bash -c "pgrep -u 900001 -f forkproxy >/dev/null"
otlp_from_guest() {
    incus exec main -- sh -ec '
        printf "\0\0\0\0\0" | curl --silent --show-error --max-time 10 --http2-prior-knowledge \
            --unix-socket /var/lib/ws/handles/otlp.sock --header "content-type: application/grpc" \
            --header "te: trailers" --data-binary @- --dump-header - --output /dev/null \
            http://localhost/opentelemetry.proto.collector.logs.v1.LogsService/Export |
            grep -qiE "^grpc-status: 0[[:space:]]*$"'
}
must "the guest's OTLP export reaches the host's collector through its socket" otlp_from_guest
# main's collector sends its metrics each minute through the host's, which keeps main's name on them.
guest_metric() {
    local n
    for _ in $(seq 24); do
        n=$(docker exec signoz-telemetrystore-clickhouse-0-0 clickhouse-client --query "SELECT count()
            FROM signoz_metrics.distributed_time_series_v4 WHERE resource_attrs['host.name'] = 'main'" 2>&1) || true
        [ "$n" -gt 0 ] 2>/dev/null && return 0
        sleep 5
    done
    echo "::error::SigNoz holds no metric of main's: '$n'"
    return 1
}
must "a metric of main's reaches SigNoz under main's name" guest_metric
# The trim drops the past days of a probe's log and keeps today's (ubuntu/roles/signoz/README.md#the-trim).
must "the trim keeps SigNoz's telemetry under the mark" "$(dirname "$0")/signoz-trim-checks.sh"
must "ClickHouse's volume holds the data, grows, and caps a full disk" "$(dirname "$0")/signoz-volume-checks.sh"
# main and the host send tokens' shapes in a span, logs and journal lines. Each reaches the host's
# SigNoz as **** (ubuntu/roles/otelcol/README.md#the-tokens-shapes).
must "a token from main or the host reaches SigNoz masked" "$(dirname "$0")/redaction-checks.sh" main
must "the host's journal keeps the collector's tokens out" "$(dirname "$0")/journal-checks.sh" otelcol-contrib.service
must "the guest holds its own values, as the host pushed them" \
    bash -c "incus exec main -- cat /etc/ws/values.yml | cmp - /etc/ws/guests/main/values.yml"
must "review's copy of its values takes WS_REVIEW" incus exec review -- grep -qxF 'WS_REVIEW: {}' /etc/ws/values.yml
# main takes no WS_IKEWARD_VIA_HOST, so its copy holds no resolver of the VPN, and it writes neither
# the resolver's file nor eth0's route for every other name.
must "the guest holds no resolver of the VPN" bash -c \
    "! incus exec main -- sh -c 'test -e /etc/systemd/resolved.conf.d/ws-vpn.conf || test -e /etc/systemd/network/10-netplan-eth0.network.d/ws-vpn.conf'"
# The guest's directory of sockets: its id passes it, and another id does not. The guests unit's
# run sets a changed mode and group back, and says so. Its log names the directory's change.
dir=/run/ws/guests/main
must "the guest's directory is root's and 0710, with its id as its group" bash -c "[ \"\$(stat -c '%a %u %g' $dir)\" = '710 0 900001' ]"
must "the directory above the guests' is root's and 0755" bash -c "[ \"\$(stat -c '%a %u %g' /run/ws/guests)\" = '755 0 0' ]"
install -d -m 0700 -g 0 "$dir"
/usr/local/bin/ws ubuntu host incus guests </dev/null >"$log" 2>&1 || cat "$log"
must "the guests unit finds the directory changed" grep -qF "set the directory $dir by systemd-tmpfiles" "$log"
must "the guests unit sets the directory back" bash -c "[ \"\$(stat -c '%a %u %g' $dir)\" = '710 0 900001' ]"
systemd-run --unit=ws-check-sock --socket-property="ListenStream=$dir/check.sock" --socket-property=SocketMode=0666 /bin/true
connects() {
    setpriv --reuid="$1" --regid="$1" --clear-groups \
        python3 -c 'import socket, sys; socket.socket(socket.AF_UNIX).connect(sys.argv[1])' "$dir/check.sock"
}
must "the guest's id connects to a socket in its directory" connects 900001
must "another id cannot pass the guest's directory" exits 1 connects 900002
# /bin/true accepts no connection, so both units may end failed, which a stop keeps: reset them.
systemctl stop ws-check-sock.socket ws-check-sock.service
systemctl reset-failed 'ws-check-sock.*'
# With no TPM, each key is sealed by the host's key and ws's agent serves it. Each agent lists the
# key of its .pub, and the guest's refuses to drop it.
keydir=/var/lib/ws/keys
must "the agent's packages are installed" dpkg -s ssh-tpm-agent tpm2-tools
lists() { SSH_AUTH_SOCK=$1 ssh-add -L | cmp - "$2"; }
must "the host's agent lists its deploy key" lists /run/ws/ssh-agent-host.sock "$keydir/host/deploy.pub"
must "main's agent lists its signing key" lists "$dir/ssh-agent.sock" "$keydir/guests/main/sign.pub"
must "no key is in a TPM's form" bash -c "[ -z \"\$(find $keydir -name '*.tpm')\" ]"
must "each sealed key is 0600" bash -c "[ -z \"\$(find $keydir -name '*.cred' ! -perm 0600)\" ] && [ -n \"\$(find $keydir -name '*.cred')\" ]"
must "no file of the keys holds a private key in the clear" bash -c "! grep -rqF 'PRIVATE KEY' $keydir"
must "main's agent refuses to drop its key" exits 1 env SSH_AUTH_SOCK="$dir/ssh-agent.sock" ssh-add -D
must "main's agent keeps its key after the refusal" lists "$dir/ssh-agent.sock" "$keydir/guests/main/sign.pub"
must "main's agent holds 64 MiB, no swap and 20 lines a burst" test "$(systemctl show -p MemoryMax,MemorySwapMax,LogRateLimitBurst \
    ws-ssh-agent@main.service | sort | paste -sd ' ')" = 'LogRateLimitBurst=20 MemoryMax=67108864 MemorySwapMax=0'
# main reaches its agent by its device ssh-agent, as its id, and holds the .pub that the host pushed
# (ubuntu/roles/incus/README.md#the-link-to-the-agent).
ssh_agent_device() { incus config device get main ssh-agent "$1"; }
must "main's device ssh-agent connects to its own directory as its id" bash -c "$(declare -f ssh_agent_device)
    [ \"\$(ssh_agent_device connect)\" = unix:$dir/ssh-agent.sock ] &&
    [ \"\$(ssh_agent_device security.uid)\" = 900001 ] && [ \"\$(ssh_agent_device security.gid)\" = 900001 ]"
must "main's device ssh-agent makes its socket in the guest root's alone, at 0600" bash -c "$(declare -f ssh_agent_device)
    [ \"\$(ssh_agent_device uid)\" = 0 ] && [ \"\$(ssh_agent_device gid)\" = 0 ] && [ \"\$(ssh_agent_device mode)\" = 0600 ]"
must "main's agent lists its key in the guest" bash -c \
    "incus exec main -- env SSH_AUTH_SOCK=/var/lib/ws/handles/ssh-agent.sock ssh-add -L | cmp - $keydir/guests/main/sign.pub"
must "main holds the host's .pub of its key" bash -c "incus exec main -- cat /root/.ssh/ws-sign.pub | cmp - $keydir/guests/main/sign.pub"
must "the image made the guest's directory of handles" incus exec main -- test -d /var/lib/ws/handles
must "ws lists main at .10 and review at .11, both running" bash -c "/usr/local/bin/ws ubuntu host guests list |
    grep -cE '^(main[[:space:]]+10.100.0.10|review[[:space:]]+10.100.0.11)[[:space:]]+Running' | grep -qx 2"
"$(dirname "$0")/disks-checks.sh"
"$(dirname "$0")/doctor-checks.sh"
"$(dirname "$0")/ci-services-checks.sh" "$image"
