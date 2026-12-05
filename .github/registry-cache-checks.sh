#!/bin/bash
# The host job's cases of the build cache's registry, as root on the host after the mirrors' cases
# (.github/workflows/host-registry.md). ci pushes BuildKit's cache to its device and reads it back.
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

cache=/var/lib/registry/cache
ref=127.0.0.1:14400/ci/cache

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
