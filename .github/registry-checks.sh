#!/bin/bash
# The host job's cases of the registry mirrors, as root on the host after main's setup
# (.github/workflows/README.md#the-registry-cases).
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"
# shellcheck source=ubuntu/checks/registry-probes.sh
. "$(dirname "$0")/../ubuntu/checks/registry-probes.sh"

mirrors=/var/lib/registry/mirrors
# The default WS_REGISTRY lists the three in this order, the Nth at port 14400+N and debug port 14500+N.
upstreams=(docker.io ghcr.io mcr.microsoft.com)
# A small public image of each, named by its upstream's own docs.
images=(docker.io/library/hello-world:latest ghcr.io/jqlang/jq:latest mcr.microsoft.com/mcr/hello-world:latest)

# hits N is the manifests' and blobs' hits that the Nth mirror counts, from its debug server.
hits() {
    local vars
    vars=$(curl --silent --fail --max-time 10 "http://127.0.0.1:$((14500 + $1))/debug/vars") || return
    hits_in "$vars"
}
# pulled_twice N IMAGE pulls IMAGE in main, removes it and pulls it again, and wants the mirror's hits up.
pulled_twice() {
    local before
    timeout 300 incus exec main -- docker pull --quiet "$2" >/dev/null
    before=$(hits "$1")
    incus exec main -- docker rmi "$2" >/dev/null
    timeout 300 incus exec main -- docker pull --quiet "$2" >/dev/null
    [ "$(hits "$1")" -gt "$before" ]
}

for n in 1 2 3; do
    up=${upstreams[n - 1]}
    must "$up's mirror runs and listens on its port alone" bash -c \
        "systemctl is-active --quiet ws-registry@$up.service && [ \"\$(ss -Hltn 'sport = :$((14400 + n))' | awk '{print \$4}')\" = 127.0.0.1:$((14400 + n)) ]"
    must "main's device registry-mirror-$n connects to its port as its id" test \
        "$(incus config device get main "registry-mirror-$n" listen),$(incus config device get main "registry-mirror-$n" connect),$(incus config device get main "registry-mirror-$n" security.uid)" = \
        "tcp:127.0.0.1:$((14400 + n)),tcp:127.0.0.1:$((14400 + n)),900001"
done
must "main holds the host's file of mirrors" bash -c "incus exec main -- cat /etc/ws/registry/mirrors.toml | cmp - /etc/ws/registry/mirrors.toml"

for n in 1 2 3; do
    must "main's second pull of ${images[n - 1]} is served by ${upstreams[n - 1]}'s mirror" pulled_twice "$n" "${images[n - 1]}"
done

must "the mirrors' dataset is a ZFS mount, which holds each mirror's data" bash -c \
    "[ \"\$(findmnt -n -o FSTYPE $mirrors)\" = zfs ] && [ -n \"\$(find $mirrors/ghcr.io -mindepth 1 -maxdepth 1)\" ]"

# A mirror that is down costs a pull its fallback: the upstream's own server, after the mirror's.
trap 'systemctl start ws-registry@ghcr.io.service' EXIT
systemctl stop ws-registry@ghcr.io.service
incus exec main -- docker rmi "${images[1]}" >/dev/null
must "main pulls from ghcr.io where its mirror is down" timeout 120 incus exec main -- docker pull --quiet "${images[1]}"
systemctl start ws-registry@ghcr.io.service
must "the mirror answers again after its start" waits 60 answers 14402

# A mirror takes no push, as a proxy refuses every write. Its own answer is a 4xx: a refused
# connection or a timeout is no refusal.
must "a mirror answers the start of an upload with a client error" bash -c \
    "code=\$(curl --silent --max-time 10 --output /dev/null --write-out '%{http_code}' --request POST http://127.0.0.1:14401/v2/ci/pushed/blobs/uploads/); [ \"\$code\" -ge 400 ] && [ \"\$code\" -lt 500 ]"
incus exec main -- docker tag "${images[0]}" 127.0.0.1:14401/ci/pushed:1
if timeout 120 incus exec main -- docker push 127.0.0.1:14401/ci/pushed:1 >/dev/null 2>&1; then
    fail "a push to a mirror passed"
fi
echo "ok: a push to a mirror fails"
