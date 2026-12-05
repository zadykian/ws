#!/bin/bash
# The host job's cases in its guest ci, as root, after the host's runs set ci up
# (.github/workflows/host.md). They check what the guest's setup wrote, Docker's forward policy and
# its published ports. Each case that expects a refusal has a control, as a broken setup refuses
# everything. Run as `incus exec ci -- bash /opt/ws/.github/guest-checks.sh`, with the ws and the
# tree that the host pushed.
set -euo pipefail

image=alpine:3.24.3@sha256:be2656061b536c1883c4034790e21d0a09c5aaaf51968b89368a3c0371ea2c9a
web='while true; do printf "HTTP/1.0 200 OK\r\n\r\nhi\n" | nc -l -p 80; done'
export HOME=/root DEBIAN_FRONTEND=noninteractive

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

refused() {
    local name=$1
    shift
    ! "$@" || fail "$name"
    echo "ok: $name"
}

fetch() {
    curl --silent --fail --max-time 5 --output /dev/null "$@"
}

# up waits for a port that a container has just published.
up() {
    local try
    for try in $(seq 30); do
        if fetch "$1"; then
            return 0
        fi
        echo "waiting for $1, try $try"
        sleep 1
    done
    return 1
}

# ci's timers hold no stamp at its first boot, so neither of apt's daily services has run. One that
# ran under the bootstrap would hold dpkg's lock, which the host checks the first run's log for.
apt_idle() {
    local status=0 unit
    for unit in apt-daily.service apt-daily-upgrade.service; do
        if [ "$(systemctl show -P InactiveExitTimestampMonotonic "$unit")" != 0 ]; then
            echo "$unit ran"
            status=1
        fi
    done
    return "$status"
}
must "apt's daily services did not run" apt_idle
apt-get install -y --no-install-recommends netcat-openbsd

# A second network, in a namespace of its own: the guest has no other. The cases below publish
# ports and reach them from there.
ip netns add lab
ip link add veth0 type veth peer name veth1
ip link set veth1 netns lab
ip addr add 10.250.0.1/24 dev veth0
ip link set veth0 up
ip netns exec lab ip addr add 10.250.0.2/24 dev veth1
ip netns exec lab ip link set veth1 up
ip netns exec lab ip link set lo up

# docker/README.md#the-forward-policy: Docker's first start may set the policy to drop, and the unit
# sets it back to accept. ci's network namespace may take the host's forwarding, so its start need
# not. The case sets drop itself: the plan must then be due, and the setup must set accept.
forward_policy() {
    local policy
    policy=$(iptables -S FORWARD | head -n 1)
    echo "$policy, ip_forward $(cat /proc/sys/net/ipv4/ip_forward)"
    [ "$policy" = '-P FORWARD ACCEPT' ] && [ "$(cat /proc/sys/net/ipv4/ip_forward)" = 1 ]
}
setup() { "$(dirname "$0")/warnings-check.sh" -- /usr/local/bin/ws ubuntu guest setup --in-place "$@" </dev/null; }
exits() {
    local want=$1 status=0
    shift
    "$@" || status=$?
    [ "$status" = "$want" ]
}
must "the plan finds nothing due, as a control" exits 0 setup --plan
iptables -P FORWARD DROP
must "a policy at drop makes the plan due" exits 2 setup --plan
must "the setup runs" setup
must "Docker's forward policy is accept after the setup, with forwarding on" forward_policy
must "the plan finds nothing due after it" exits 0 setup --plan
# A guest's secrets are its host's: guest-secrets-checks.sh prints its own cases.
bash "$(dirname "$0")/guest-secrets-checks.sh"

# A guest runs no SigNoz and ends no tunnel of its own, so its miserc names its env alone. The key
# of the mode that ran both is unknown, so the plan refuses it before any write.
must "the guest's miserc names the env guest alone" grep -qxF 'ws = ["guest"]' /etc/mise/miserc.toml
refused "the guest holds /opt/signoz" test -e /opt/signoz
refused "the guest holds wg0" ip link show wg0
self_contained_refused() {
    local saved out status=0
    saved=$(mktemp)
    cp -p /etc/ws/values.yml "$saved"
    printf 'WS_SELF_CONTAINED: true\n' >>/etc/ws/values.yml
    out=$(/usr/local/bin/ws ubuntu guest setup --in-place --plan </dev/null 2>&1) || status=$?
    cp -p "$saved" /etc/ws/values.yml
    rm -f "$saved"
    echo "exit $status: $out"
    [ "$status" = 1 ] && grep -q WS_SELF_CONTAINED <<<"$out"
}
must "WS_SELF_CONTAINED in the values fails the setup's plan" self_contained_refused

# Hooks in git's config came in git 2.54, which Ubuntu 26.04 lacks. The guest's image holds Ubuntu's
# git, so ws's git comes from the git-core PPA, whose source mise wrote, with the PPA's suffix.
git_from_ppa() {
    local version
    version=$(git version | sed -n 's/^git version \([0-9][0-9]*\.[0-9][0-9]*\).*/\1/p')
    echo "git $version"
    [ "$(printf '%s\n' "$version" 2.54 | sort -V | head -n 1)" = 2.54 ] &&
        test -f /etc/apt/sources.list.d/mise-git-core.sources &&
        dpkg-query -W git | grep -q ppa
}
must "git is 2.54 or above, from the git-core PPA" git_from_ppa

must "dotnet lists devtools' SDKs alone, which roslyn-language-server finds" \
    "$(dirname "$0")/dotnet-checks.sh"

# What the runs wrote, which needs no container. The plans that must fail, from /opt/ws and with a
# unit's line dropped. The values file, which the host pushed and compares with its own.
must "the plans that must fail do" "$(dirname "$0")/guest-plan.sh"
must "the values file is root's at 600" test "$(stat -c '%u:%g %a' /etc/ws/values.yml)" = '0:0 600'

# Fresh loads a malformed config with its defaults and exits 0, so this reads what it loaded.
fresh_config() {
    local shown
    shown=$(mktemp)
    fresh --cmd config show >"$shown" &&
        "$(dirname "$0")/fresh-config-check.sh" /root/.config/fresh/config.json "$shown"
}
must "Fresh loads the config that ws wrote" fresh_config

# The installed rex is Superlogical's, by ws's pin: Ubuntu's archive holds another rex of a higher
# version (ubuntu/roles/rex/README.md#the-pin). apt-cache policy marks the installed version by ***.
rex_origin() {
    apt-cache policy rex | awk '/^ \*\*\* / { mine = 1; next } /^     [^ ]/ { mine = 0 }
        mine && $2 == "https://pkgs.superlogical.com/rex/apt" { found = 1 } END { exit !found }'
}
must "the installed rex comes from Superlogical's repository" rex_origin
must "rex runs" rex version

# Rex's skill and hook are claude's after the setup (ubuntu/roles/rex/README.md#the-skill). The
# hook's command, run bare as its wrapper's || true would hide a failure, exits 0 and prints
# nothing with no REX_BLOCK, outside a pane, as in a fork.
rex_skill_current() {
    rex skill status --json | jq -e '[.harnesses[] | select(.id == "claude") | .items[].state] == ["current", "current"]'
}
rex_hook_quiet() {
    local out
    out=$(env -u REX_BLOCK rex __internal session-start --agent claude 2>&1 \
        <<<'{"hook_event_name":"SessionStart"}') || return 1
    [ -z "$out" ]
}
must "rex skill status names claude's skill and hook current" rex_skill_current
must "the skill's check finds nothing due" /usr/local/bin/ws ubuntu guest rex skill --check
must "Rex's hook prints nothing outside a pane" rex_hook_quiet

# claude's settings hold the developer set's rules and the role's choices, as its files give them,
# and both caps on agents at the guest's nproc. A run after two choices are dropped, one changed
# and a cap changed puts back the dropped, keeps the choice and holds the cap. env's other keys
# stay, and its check then passes (ubuntu/roles/claude/README.md#user-settings). The file is put
# back after.
must "claude's settings hold the developer set, the choices and the caps, and keep the user's" \
    "$(dirname "$0")/claude-settings-checks.sh"

# claude lists the toolkit's marketplace and its plugins on for root, and the check of a second run
# finds nothing due (internal/claudecfg/README.md#the-toolkit).
must "claude lists the toolkit and its plugins on at user scope" \
    "$(dirname "$0")/claude-toolkit-checks.sh" /root/.local/bin/claude
must "the toolkit's check finds nothing due" /usr/local/bin/ws ubuntu guest claude plugins --check

# An empty commit, made in a new repository, has git sign by the host's agent and verify, and
# carries the one trailer that ws's hook adds. It reads the pushed .pub, ~/.gitconfig's include
# of /etc/ws/gitconfig, and /etc/ws/allowed_signers as git reads them. The file's text alone cannot
# tell that git opens a path, or runs the hook.
signed_commit() {
    local repo status trailers
    repo=$(mktemp -d)
    git -C "$repo" -c init.defaultBranch=main init -q
    git -C "$repo" commit -q --allow-empty -m check
    status=$(git -C "$repo" log -1 --format=%G?)
    trailers=$(git -C "$repo" log -1 --format=%B | grep -c '^Co-authored-by: zadykian <me@zadykian.dev>$' || true)
    rm -rf "$repo"
    echo "signature $status, $trailers trailer(s)"
    [ "$status" = G ] && [ "$trailers" = 1 ]
}
must "root signs a commit, git verifies it, and it holds one co-author trailer" signed_commit

# The guest holds no private key, under any name, a hand-made key for GitHub included. git's program
# names the host's agent, so a commit signs from an environment with no agent too
# (ubuntu/roles/git/README.md#signing).
no_private_key() { ! grep -rqF 'PRIVATE KEY' /root/.ssh 2>/dev/null; }
must "the guest holds no private key in /root/.ssh" no_private_key
must "the guest's old signing key is gone" test ! -e /root/.ssh/ws-sign
signing_program() { [ "$(git config --get gpg.ssh.program)" = /etc/ws/agent-ssh-keygen ]; }
must "git's gpg.ssh.program is the agent's script" signing_program
# HOME alone stays, as git finds root's config by it.
cleared_commit() {
    local repo
    repo=$(mktemp -d)
    git -C "$repo" -c init.defaultBranch=main init -q
    env -i HOME=/root /usr/bin/git -C "$repo" commit -q -S --allow-empty -m check &&
        env -i HOME=/root /usr/bin/git -C "$repo" verify-commit HEAD
    local status=$?
    rm -rf "$repo"
    return "$status"
}
must "a commit from a cleared environment signs and verifies" cleared_commit

# The signing key's .pub has no key file beside it, and the host's agent lists it, so list shows
# it with the store host, and exits 0.
signing_key_listed() {
    local keys
    keys=$(ws ubuntu ssh list) || return 1
    echo "$keys"
    awk -F'\t' '$1 == "ws-sign" && $4 == "host" { found = 1 } END { exit !found }' <<<"$keys"
}
must "ws ubuntu ssh list shows the signing key ws-sign, from the host" signing_key_listed

# gh holds no token: its login is the placeholder, and it calls the host's git proxy by its socket
# (ubuntu/roles/devtools/README.md#gh). git-proxy-checks.sh reaches GitHub through it.
gh_placeholder() { [ "$(grep -c 'oauth_token:' /root/.config/gh/hosts.yml)" = "$(grep -cx '[[:space:]]*oauth_token: ws-git-proxy' /root/.config/gh/hosts.yml)" ]; }
must "gh's login holds the placeholder alone" gh_placeholder
must "gh calls GitHub by the git proxy's socket" test "$(GH_TELEMETRY=0 gh config get http_unix_socket)" = /var/lib/ws/handles/git-proxy-gh.sock
# git leads GitHub's URLs, ssh's forms too, to the git proxy's port, and holds no credential program
# (ubuntu/roles/git/README.md#git-credentials).
for url in https://github.com/zadykian/ws git@github.com:zadykian/ws; do
    must "git leads $url to the git proxy" \
        test "$(git ls-remote --get-url "$url")" = http://127.0.0.1:14380/github.com/zadykian/ws
done
refused "root's git holds a credential program" git config --get-regexp '^credential[.]'

# The pulls ahead of the runs, as a run of an image not yet pulled warns.
must "docker pulls the image" docker pull -q "$image"
must "docker runs a container" docker run --rm "$image" true
must "a container reaches the internet" \
    docker run --rm "$image" wget -qO /dev/null --timeout=10 http://example.com
# Docker's containers send OTLP/gRPC to the bridge address, and the collector takes it
# (ubuntu/roles/otelcol/README.md#dockers-containers).
must "a container's OTLP reaches the collector on the bridge address" "$(dirname "$0")/otlp-checks.sh" "$image"
# The guest's collector masks a token's shape, which the host's case reads in SigNoz, as SigNoz runs
# on the host.

# A port published with no address goes on loopback, as a guest holds no filter
# (ubuntu/roles/docker/README.md#published-ports). It answers on the host, not on the
# address of another network. The control publishes on every address, which the lab reaches.
# The control has a name of its own: Docker removes a stopped --rm container a moment after its
# stop returns, and refuses the name until then.
docker run -d --rm --name ws-web-all -p 0.0.0.0:8083:80 "$image" sh -c "$web" >/dev/null
must "a port published on every address answers on loopback" up http://127.0.0.1:8083/
must "a port published on every address answers on another network" \
    ip netns exec lab curl --silent --fail --max-time 5 --output /dev/null http://10.250.0.1:8083/
docker stop -t 0 ws-web-all >/dev/null
docker run -d --rm --name ws-web -p 8082:80 "$image" sh -c "$web" >/dev/null
must "a port published with no address answers on loopback" up http://127.0.0.1:8082/
refused "a port published with no address answers on another network" \
    ip netns exec lab curl --silent --fail --max-time 5 --output /dev/null http://10.250.0.1:8082/
docker stop -t 0 ws-web >/dev/null

docker run -d --rm --name ws-probe -p 127.0.0.1:18080:80 "$image" sh -c "$web" >/dev/null
address=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' ws-probe)
must "root reaches a container's address" up "http://$address/"
must "root reaches a published port" fetch http://127.0.0.1:18080/
docker stop -t 0 ws-probe >/dev/null

# The places that keep text hold no line with a token's shape.
must "the history, claude's files and the journal keep no token's shape" "$(dirname "$0")/kept-text-checks.sh"

# The shell's line refuses a link at ~/.bashrc. A dry run is enough, as the refusal is in the plan.
mv /root/.bashrc /root/.bashrc.orig
ln -s /etc/hostname /root/.bashrc
# ws unit picks its side by the directory mise runs in, so the call runs in the guest's.
if out=$(cd /opt/ws/ubuntu/guest && ws unit write --dry-run file/shell-bashrc-line 2>&1); then
    fail "ws unit write planned through a link at ~/.bashrc"
fi
must "a link at ~/.bashrc is refused" grep -q 'is a link to /etc/hostname' <<<"$out"
rm /root/.bashrc
mv /root/.bashrc.orig /root/.bashrc

# ci reaches the host's apt cache by its device, on its loopback. The cache serves Ubuntu's archive
# alone, takes no CONNECT, and refuses the expiry page that its password shuts.
cache=http://127.0.0.1:3142
codename=$(. /etc/os-release && echo "$VERSION_CODENAME")
status() { curl --silent --max-time 10 --output /dev/null --write-out '%{http_code}' -x "$cache" "$1"; }
must "ci's probe names the cache for Ubuntu's archive" test \
    "$(runuser -u _apt -- /usr/local/sbin/ws-apt-cache-detect http://archive.ubuntu.com/ubuntu/dists/)" = "$cache"
must "the cache serves Ubuntu's archive to ci" test "$(status "http://archive.ubuntu.com/ubuntu/dists/$codename/InRelease")" = 200
must "the cache refuses another host" test "$(status http://deb.debian.org/debian/dists/stable/InRelease)" = 403
must "the cache refuses the host's bridge" test "$(status http://10.100.0.1/)" = 403
refused "the cache refuses CONNECT" curl --silent --fail --max-time 10 --proxytunnel -x "$cache" https://archive.ubuntu.com/ubuntu/
# The page is the cache's own, so the request goes to it and not through it: as a proxy, it
# answers 403 for its own address.
must "the cache refuses the expiry to ci" test "$(curl --silent --max-time 10 --output /dev/null \
    --write-out '%{http_code}' "$cache/acng-report.html?doExpire=Start+Expiration&abortOnErrors=aOe")" = 401
