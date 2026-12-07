#!/bin/bash
# The host job's cases of ci's git proxy, as root on the host, after the secrets task's run sealed
# the job's token (.github/workflows/host.md). secrets-key-checks.sh runs it with its file of the
# values, which no output may hold. The cases with GitHub call its API by the job's token,
# read-only.
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

values=$1
sock=/run/ws/guests/ci/git-proxy-gh.sock
gitsock=/run/ws/guests/ci/git-proxy-git.sock
unit=ws-git-proxy@ci
log=$(mktemp)

exits() {
    local want=$1 status=0
    shift
    "$@" || status=$?
    [ "$status" = "$want" ]
}
connects() {
    setpriv --reuid="$1" --regid="$1" --clear-groups \
        python3 -c 'import socket, sys; socket.socket(socket.AF_UNIX).connect(sys.argv[1])' "$sock"
}
# status URL [CURL ARGS...]: the git proxy's status for a call to URL, whose host is the Host.
status() {
    local url=$1
    shift
    curl -s -o /dev/null -w '%{http_code}' --unix-socket "$sock" "$@" "$url"
}

# gitstatus URL: the status of git's socket for a call to URL, whose host is the Host.
gitstatus() { curl -s -o /dev/null -w '%{http_code}' --unix-socket "$gitsock" "$1"; }

# No GitHub: the socket, its gate, the sandbox and the routes that never dial.
must "ci's git proxy's socket is on" systemctl is-active --quiet "$unit.socket"
must "the sockets are root's and 0666" test "$(stat -c '%a %U' "$sock" "$gitsock")" = $'666 root\n666 root'
must "the guest's id connects to its git proxy" connects 900001
must "another id cannot reach it" exits 1 connects 900002
# systemd drops a range that a wider one of the list holds, so ::/96 stands for ::1. The NAT64 and
# 6to4 forms of the IPv4 ranges are denied too.
denied=$(systemctl show -P IPAddressDeny "$unit.service")
for range in 127.0.0.0/8 ::/96 10.0.0.0/8 172.16.0.0/12 192.168.0.0/16 169.254.0.0/16 fc00::/7 fe80::/10 \
    64:ff9b::/104 64:ff9b::7f00:0/104 64:ff9b:1::7f00:0/104 2002::/16; do
    must "the service denies $range" grep -qwF -- "$range" <<<"$denied"
done
must "the service allows resolved's stub" grep -qxF 127.0.0.53/32 <(systemctl show -P IPAddressAllow "$unit.service" | tr ' ' '\n')
must "every git proxy loads the App's key" grep -qxF LoadCredentialEncrypted=ws-github-app-private-key <(systemctl cat "$unit.service")
must "ci's git proxy loads no git tokens" bash -c "! systemctl cat $unit.service | grep -qF ws-git-tokens"
must "Host 127.0.0.1 gets 403" test "$(status http://127.0.0.1/)" = 403
must "a Host off the list gets 403" test "$(status http://example.com/)" = 403
must "git's loopback on gh's socket gets 403" test "$(status http://127.0.0.1:14380/github.com/zadykian/ws.git/info/refs)" = 403
must "a server's route on git's socket gets 404 on ci" test "$(gitstatus http://127.0.0.1:14380/git.ws.invalid/r.git/info/refs)" = 404
must "GitHub's API on git's socket gets 403" test "$(gitstatus http://api.github.com/installation/repositories)" = 403
must "git's servers file names the key, root's and 0644" bash -c "grep -qxF \"key = 'git.ws.invalid'\" /etc/ws/git-proxy/git-servers.toml &&
    test \"\$(stat -c '%a %U' /etc/ws/git-proxy/git-servers.toml)\" = '644 root'"
must "git's servers file holds no value" exits 1 grep -qF -f "$values" /etc/ws/git-proxy/git-servers.toml

# With GitHub: the job's token reaches its API through the git proxy, and a guest's own goes.
must "GitHub answers the host's token" test "$(status http://api.github.com/installation/repositories)" = 200
must "a guest's own Authorization is dropped" \
    test "$(status http://api.github.com/installation/repositories -H 'Authorization: token made-up')" = 200
must "the tarball's redirect to codeload goes back as sent" grep -qE '^302 https://codeload\.github\.com/' \
    <(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' --unix-socket "$sock" http://api.github.com/repos/zadykian/ws/tarball)
# ci's curl and gh reach GitHub by its device git-proxy-gh, with no token of ci's
# (ubuntu/roles/devtools/README.md#gh).
in_ci() { incus exec ci -- env -i HOME=/root PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin "$@"; }
must "ci's curl reaches GitHub by gh's socket" test "$(in_ci curl -s -o /dev/null -w '%{http_code}' \
    --unix-socket /var/lib/ws/handles/git-proxy-gh.sock http://api.github.com/repos/zadykian/ws)" = 200
must "ci's gh reads ws's repository" test "$(in_ci gh api repos/zadykian/ws --jq .full_name)" = zadykian/ws
must "ci's git lists ws's main by the git proxy's port" grep -qE $'\trefs/heads/main$' \
    <(in_ci git ls-remote https://github.com/zadykian/ws refs/heads/main)

# The journal: a line a call, and no value, compared and never printed.
journalctl -u "$unit.service" -o cat --no-pager >"$log"
must "the journal holds a line a call" grep -qF 'guest=ci method="GET" host="api.github.com" path="/installation/repositories" status=200' "$log"
must "the journal holds no value" exits 1 grep -qF -f "$values" "$log"
rm -f -- "$log"
