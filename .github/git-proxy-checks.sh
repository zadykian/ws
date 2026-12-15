#!/bin/bash
# The host job's cases of main's git proxy, as root on the host
# (.github/workflows/README.md#the-host-job). secrets-key-checks.sh runs this with its file of the
# values, which no output may hold. CI holds no real key: GitHub refuses the made-up key's JWT, so
# the cases with GitHub read public files alone.
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

values=$1
sock=/run/ws/guests/main/git-proxy-gh.sock
gitsock=/run/ws/guests/main/git-proxy-git.sock
unit=ws-git-proxy@main
log=$(mktemp)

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
must "main's git proxy's socket is on" systemctl is-active --quiet "$unit.socket"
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
must "every git proxy loads git's tokens" grep -qxF LoadCredentialEncrypted=ws-git-tokens <(systemctl cat "$unit.service")
must "main's git proxy allows no floor, as this runner has no profile" bash -c "! systemctl cat $unit.service | grep -qF WS_GIT_PROXY_ALLOW"
must "Host 127.0.0.1 gets 403" test "$(status http://127.0.0.1/)" = 403
must "a Host off the list gets 403" test "$(status http://example.com/)" = 403
must "git's loopback on gh's socket gets 403" test "$(status http://127.0.0.1:14380/github.com/zadykian/ws.git/info/refs)" = 403
# main's git proxy holds the server of git.ws.invalid, whose name resolves nowhere, so its route
# gets 502. A key of no server gets 404.
must "a server's route on git's socket gets 502 on main" test "$(gitstatus http://127.0.0.1:14380/git.ws.invalid/r.git/info/refs)" = 502
must "a key of no server gets 404 on git's socket" test "$(gitstatus http://127.0.0.1:14380/git.none.invalid/r.git/info/refs)" = 404
must "GitHub's API on git's socket gets 403" test "$(gitstatus http://api.github.com/installation/repositories)" = 403
must "git's servers file names the key, root's and 0644" bash -c "grep -qxF \"key = 'git.ws.invalid'\" /etc/ws/git-proxy/git-servers.toml &&
    test \"\$(stat -c '%a %U' /etc/ws/git-proxy/git-servers.toml)\" = '644 root'"
must "git's servers file holds no value" exits 1 grep -qF -f "$values" /etc/ws/git-proxy/git-servers.toml

# With GitHub: a host that takes no token reaches it as is. A host that takes one asks the App's
# installation for it first. GitHub refuses the made-up key's JWT, so the call gets 502.
readme=http://raw.githubusercontent.com/zadykian/ws/main/README.md
must "a host that takes no token reaches GitHub" test "$(status "$readme")" = 200
must "a made-up key gets 502 on a host that takes the token" test "$(status http://api.github.com/repos/zadykian/ws)" = 502
must "a made-up key gets 502 on git's loopback" test "$(gitstatus http://127.0.0.1:14380/github.com/zadykian/ws.git/info/refs)" = 502
# main's curl, gh and git reach the git proxy by the device git-proxy-gh and its port. They hold no
# token of their own (ubuntu/roles/devtools/README.md#gh).
in_main() { incus exec main -- env -i HOME=/root PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin "$@"; }
must "main's curl reaches GitHub by gh's socket" test "$(in_main curl -s -o /dev/null -w '%{http_code}' \
    --unix-socket /var/lib/ws/handles/git-proxy-gh.sock "$readme")" = 200
must "main's gh reaches the git proxy by the socket" grep -q 502 <(in_main gh api repos/zadykian/ws 2>&1 || true)
must "main's git reaches the git proxy by the port" grep -q 502 <(in_main git ls-remote https://github.com/zadykian/ws refs/heads/main 2>&1 || true)

# The journal: a line a call, and no value, compared and never printed.
journalctl -u "$unit.service" -o cat --no-pager >"$log"
must "the journal holds a line a call" grep -qF 'guest=main method="GET" host="raw.githubusercontent.com" path="/zadykian/ws/main/README.md" status=200' "$log"
must "the journal names the refused mint" grep -qF 'host="api.github.com" path="/repos/zadykian/ws" status=502 error="GET /app/installations: GitHub answered 4' "$log"
must "the journal holds no value" exits 1 grep -qF -f "$values" "$log"
rm -f -- "$log"
