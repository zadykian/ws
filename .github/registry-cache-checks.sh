#!/bin/bash
# The host job's cases of the build cache's registry, as root on the host after the mirrors' cases
# (.github/workflows/host-registry.md). ci pushes BuildKit's cache to its device and reads it back.
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

cache=/var/lib/registry/cache
ref=127.0.0.1:14400/ci/cache

# listens PORT waits at most 60 seconds for the registry at PORT to answer.
listens() {
    for _ in $(seq 60); do
        if curl --silent --fail --max-time 2 --output /dev/null "http://127.0.0.1:$1/v2/"; then return 0; fi
        sleep 1
    done
    return 1
}
# passes_mark DATASET waits at most 30 seconds for ZFS to count the bytes that DATASET refers to past 80% of its refquota.
passes_mark() {
    local held quota
    for _ in $(seq 30); do
        read -r held quota < <(zfs get -Hp -o value referenced,refquota "$1" | paste -sd ' ')
        if [ $((held * 100)) -gt $((quota * 80)) ]; then return 0; fi
        sleep 1
    done
    return 1
}
# wipes_past_the_mark DIR DATASET MIB writes MIB mebibytes of noise below DIR, which passes the mark of
# DATASET, and runs the wipe's unit, which must empty DIR.
wipes_past_the_mark() {
    dd if=/dev/urandom of="$1/filler" bs=1M count="$3" status=none || return 1
    passes_mark "$2" || return 1
    timeout 120 systemctl start ws-registry-wipe.service || return 1
    [ -z "$(find "$1" -mindepth 1 -maxdepth 1)" ] && [ "$(findmnt -n -o FSTYPE "$1")" = zfs ]
}

# build_cached runs in ci. A first build exports its cache to the registry and the local cache goes.
# A second build, from the registry alone, must find its RUN step cached. The base image may stay in
# the store, so any other CACHED step proves nothing.
build_cached() {
    incus exec ci -- bash -s -- "$ref" <<'IN'
set -euo pipefail
dir=$(mktemp -d)
printf '%s\n' 'FROM docker.io/library/busybox:latest' 'RUN echo built >/stamp' >"$dir/Dockerfile"
timeout 300 docker buildx build --quiet --cache-to "type=registry,ref=$1,mode=max" "$dir" >/dev/null
docker builder prune --all --force >/dev/null
log=$(timeout 300 docker buildx build --progress=plain --cache-from "type=registry,ref=$1" "$dir" 2>&1)
step=$(printf '%s\n' "$log" | sed -n 's/^#\([0-9][0-9]*\) \[[^]]*\] RUN echo built.*/\1/p' | head -n 1)
rm -rf "$dir"
[ -n "$step" ] && printf '%s\n' "$log" | grep -qx "#$step CACHED"
IN
}

must "the cache's registry runs and listens on its port alone" bash -c \
    "systemctl is-active --quiet ws-registry@cache.service && [ \"\$(ss -Hltn 'sport = :14400' | awk '{print \$4}')\" = 127.0.0.1:14400 ]"
must "the cache's unit writes its own dataset alone" test \
    "$(systemctl show --property ReadWritePaths --value ws-registry@cache.service)" = "$cache"
must "the cache's dataset is a ZFS mount" test "$(findmnt -n -o FSTYPE $cache)" = zfs
must "ci's device registry-cache connects to its port as its id" test \
    "$(incus config device get ci registry-cache listen),$(incus config device get ci registry-cache connect),$(incus config device get ci registry-cache security.uid)" = \
    "tcp:127.0.0.1:14400,tcp:127.0.0.1:14400,900001"
must "ci pushes a build cache and reads it back" build_cached
must "the registry holds the cache's repository" bash -c \
    "curl --silent --fail --max-time 10 http://127.0.0.1:14400/v2/ci/cache/tags/list | grep -q '\"latest\"'"

# The wipe's unit does nothing under the mark: the cache of the build stays.
must "the wipe's timer is enabled" systemctl is-enabled --quiet ws-registry-wipe.timer
must "a run of the wipe under the mark keeps the cache" bash -c \
    "timeout 120 systemctl start ws-registry-wipe.service && curl --silent --fail --max-time 10 http://127.0.0.1:14400/v2/ci/cache/tags/list | grep -q '\"latest\"'"
# 850 MiB passes 80% of the cache's 1 GiB, and the mirrors' 4 GiB takes 3300 MiB. A dataset past
# the mark is emptied whole. The mount stays, and its registry answers again.
must "the wipe empties the cache's dataset past the mark" wipes_past_the_mark "$cache" ws/registry/cache 850
must "the cache's registry answers again, with the repository gone" bash -c \
    "$(declare -f listens); listens 14400 && [ \"\$(curl --silent --max-time 10 --output /dev/null --write-out '%{http_code}' http://127.0.0.1:14400/v2/ci/cache/tags/list)\" = 404 ]"
must "the wipe empties the mirrors' dataset past the mark" wipes_past_the_mark /var/lib/registry/mirrors ws/registry/mirrors 3300
must "each mirror answers again" bash -c "$(declare -f listens); listens 14401 && listens 14402 && listens 14403"
