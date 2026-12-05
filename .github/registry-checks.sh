#!/bin/bash
# The host job's cases of the registry mirrors, as root on the host after ci's setup
# (.github/workflows/host-registry.md). They check each mirror's data, ci's devices and its file of
# mirrors. A second pull in ci must come from its mirror, a pull must pass where the mirror is down,
# and a mirror must answer a write with a client error. guest-checks.sh checks the guest's end.
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

mirrors=/var/lib/registry/mirrors
# The default WS_REGISTRY lists the three in this order, the Nth at port 14400+N and debug port 14500+N.
upstreams=(docker.io ghcr.io mcr.microsoft.com)
# A small public image of each, named by its upstream's own docs.
images=(docker.io/library/hello-world:latest ghcr.io/jqlang/jq:latest mcr.microsoft.com/mcr/hello-world:latest)

# hits N is the manifests' and blobs' hits that the Nth mirror counts, from its debug server.
hits() {
    curl --silent --fail --max-time 10 "http://127.0.0.1:$((14500 + $1))/debug/vars" |
        grep -oiE '"hits": *[0-9]+' | grep -oE '[0-9]+' | awk '{s += $1} END {print s + 0}'
}
# pulled_twice N IMAGE pulls IMAGE in ci, removes it and pulls it again, and wants the mirror's hits up.
pulled_twice() {
    local before
    timeout 300 incus exec ci -- docker pull --quiet "$2" >/dev/null
    before=$(hits "$1")
    incus exec ci -- docker rmi "$2" >/dev/null
    timeout 300 incus exec ci -- docker pull --quiet "$2" >/dev/null
    [ "$(hits "$1")" -gt "$before" ]
}
# listens N waits at most 60 seconds for the Nth mirror to answer.
listens() {
    for _ in $(seq 60); do
        if curl --silent --fail --max-time 2 --output /dev/null "http://127.0.0.1:$((14400 + $1))/v2/"; then return 0; fi
        sleep 1
    done
    return 1
}

for n in 1 2 3; do
    up=${upstreams[n - 1]}
    must "$up's mirror runs and listens on its port alone" bash -c \
        "systemctl is-active --quiet ws-registry@$up.service && [ \"\$(ss -Hltn 'sport = :$((14400 + n))' | awk '{print \$4}')\" = 127.0.0.1:$((14400 + n)) ]"
    must "ci's device registry-mirror-$n connects to its port as its id" test \
        "$(incus config device get ci "registry-mirror-$n" listen),$(incus config device get ci "registry-mirror-$n" connect),$(incus config device get ci "registry-mirror-$n" security.uid)" = \
        "tcp:127.0.0.1:$((14400 + n)),tcp:127.0.0.1:$((14400 + n)),900001"
done
must "ci holds the host's file of mirrors" bash -c "incus exec ci -- cat /etc/ws/registry/mirrors.toml | cmp - /etc/ws/registry/mirrors.toml"

for n in 1 2 3; do
    must "ci's second pull of ${images[n - 1]} is served by ${upstreams[n - 1]}'s mirror" pulled_twice "$n" "${images[n - 1]}"
done

must "the mirrors' dataset is a ZFS mount, which holds each mirror's data" bash -c \
    "[ \"\$(findmnt -n -o FSTYPE $mirrors)\" = zfs ] && [ -n \"\$(find $mirrors/ghcr.io -mindepth 1 -maxdepth 1)\" ]"

# A mirror that is down costs a pull its fallback: the upstream's own server, after the mirror's.
trap 'systemctl start ws-registry@ghcr.io.service' EXIT
systemctl stop ws-registry@ghcr.io.service
incus exec ci -- docker rmi "${images[1]}" >/dev/null
must "ci pulls from ghcr.io where its mirror is down" timeout 120 incus exec ci -- docker pull --quiet "${images[1]}"
systemctl start ws-registry@ghcr.io.service
must "the mirror answers again after its start" listens 2

# A mirror takes no push, as a proxy refuses every write. Its own answer is a 4xx: a refused
# connection or a timeout is no refusal.
must "a mirror answers the start of an upload with a client error" bash -c \
    "code=\$(curl --silent --max-time 10 --output /dev/null --write-out '%{http_code}' --request POST http://127.0.0.1:14401/v2/ci/pushed/blobs/uploads/); [ \"\$code\" -ge 400 ] && [ \"\$code\" -lt 500 ]"
incus exec ci -- docker tag "${images[0]}" 127.0.0.1:14401/ci/pushed:1
if timeout 120 incus exec ci -- docker push 127.0.0.1:14401/ci/pushed:1 >/dev/null 2>&1; then
    fail "a push to a mirror passed"
fi
echo "ok: a push to a mirror fails"
