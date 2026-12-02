#!/bin/bash
# The host job's cases of the host's apt cache, as root on the host, after its first setup
# (.github/workflows/host.md). They check acng's bind, the probe, the admin password, ci's device and
# socket, its git proxy devices, and that ci's packages came through the cache. guest-checks.sh
# checks the guest's end.
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

dir=/run/ws/guests/ci
expire='http://127.0.0.1:3142/acng-report.html?doExpire=Start+Expiration&abortOnErrors=aOe'
log=/var/log/apt-cacher-ng/apt-cacher.log

# detect URI is what apt's probe prints for URI, run as apt runs it.
detect() { runuser -u _apt -- /usr/local/sbin/ws-apt-cache-detect "$1"; }
# listeners is the addresses that port 3142 listens on.
listeners() { ss -Hltn 'sport = :3142' | awk '{print $4}' | paste -sd ' '; }
forward_device() { for k in listen connect security.uid security.gid uid gid mode; do printf '%s,' "$(incus config device get ci "$1" $k)"; done; }

first=$(awk 'NF && $1 !~ /^#/ {print $1; exit}' /etc/apt-cacher-ng/backends_ubuntu)
must "acng listens on the loopback alone" test "$(listeners)" = 127.0.0.1:3142
must "the host's probe names the cache for its first backend" test "$(detect "${first%/}/dists/")" = http://127.0.0.1:3142
must "the host's probe names no cache for another host" test "$(detect http://deb.debian.org/debian/)" = DIRECT
must "the expiry page asks for the password" test "$(curl --silent --output /dev/null --write-out '%{http_code}' "$expire")" = 401
must "ci's device apt-cache connects as its id, to its socket" test "$(forward_device apt-cache)" = \
    "tcp:127.0.0.1:3142,unix:$dir/apt-cache.sock,900001,900001,,,,"
must "ci's apt cache socket listens, open to all and root's" bash -c \
    "systemctl is-active --quiet ws-apt-cache@ci.socket && test \"\$(stat -c '%a %u %g' $dir/apt-cache.sock)\" = '666 0 0'"
# lazygit is a guest's package alone, and acng logs |O| for a hit and a miss, so a run that restored
# the store passes too. Only a remapped request's path starts with uburep/. Each client is 127.0.0.1.
must "ci's packages came through the cache" grep -Eq \
    '\|O\|[0-9]+\|127\.0\.0\.1\|uburep/pool/universe/l/lazygit/lazygit_[^|]+\.deb$' "$log"
# ci reaches its git proxy by gh's socket and git's port, devices that connect as its id
# (ubuntu/roles/incus/handles.md#the-links-to-the-git-proxy). Only gh's socket takes an owner.
must "ci's device git-proxy-gh connects as its id, its socket root's at 0600" test "$(forward_device git-proxy-gh)" = \
    "unix:/var/lib/ws/handles/git-proxy-gh.sock,unix:$dir/git-proxy-gh.sock,900001,900001,0,0,0600,"
must "ci's device git-proxy-git listens on git's port and connects as its id" test "$(forward_device git-proxy-git)" = \
    "tcp:127.0.0.1:14380,unix:$dir/git-proxy-git.sock,900001,900001,,,,"
