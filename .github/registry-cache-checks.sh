#!/bin/bash
# The host job's cases of the build cache's registry, as root on the host after the mirrors' cases
# (.github/workflows/README.md#the-registry-cases). main pushes BuildKit's cache to its device and
# reads it back.
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"
# shellcheck source=ubuntu/checks/registry-probes.sh
. "$(dirname "$0")/../ubuntu/checks/registry-probes.sh"

cache=/var/lib/registry/cache
ref=127.0.0.1:14400/ci/cache

# past_mark DATASET holds where ZFS counts the bytes that DATASET refers to past 80% of its refquota.
past_mark() {
    local held quota
    read -r held quota < <(zfs get -Hp -o value referenced,refquota "$1" | paste -sd ' ')
    [ $((held * 100)) -gt $((quota * 80)) ]
}
# wipes_past_the_mark DIR DATASET writes noise below DIR to 82% of DATASET's refquota, past its mark,
# and runs the wipe's unit, which must empty DIR. The refquota is a share of the pool, 5% by default.
wipes_past_the_mark() {
    local quota
    quota=$(zfs get -Hp -o value refquota "$2") || return 1
    dd if=/dev/urandom of="$1/filler" bs=1M count=$((quota * 82 / 100 / 1048576)) status=none || return 1
    waits 30 past_mark "$2" || return 1
    timeout 120 systemctl start ws-registry-wipe.service || return 1
    [ -z "$(find "$1" -mindepth 1 -maxdepth 1)" ] && [ "$(findmnt -n -o FSTYPE "$1")" = zfs ]
}

# build_cached runs in main. A first build exports its cache to the registry and the local cache goes.
# A second build, from the registry alone, must find its RUN step cached. The base image may stay in
# the store, so any other CACHED step proves nothing.
build_cached() {
    incus exec main -- bash -s -- "$ref" <<'IN'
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
must "main's device registry-cache connects to its port as its id" test \
    "$(incus config device get main registry-cache listen),$(incus config device get main registry-cache connect),$(incus config device get main registry-cache security.uid)" = \
    "tcp:127.0.0.1:14400,tcp:127.0.0.1:14400,900001"
must "main pushes a build cache and reads it back" build_cached
must "the registry holds the cache's repository" bash -c \
    "curl --silent --fail --max-time 10 http://127.0.0.1:14400/v2/ci/cache/tags/list | grep -q '\"latest\"'"

# The wipe's unit does nothing under the mark: the cache of the build stays.
must "the wipe's timer is enabled" systemctl is-enabled --quiet ws-registry-wipe.timer
must "a run of the wipe under the mark keeps the cache" bash -c \
    "timeout 120 systemctl start ws-registry-wipe.service && curl --silent --fail --max-time 10 http://127.0.0.1:14400/v2/ci/cache/tags/list | grep -q '\"latest\"'"
# A dataset past the mark is emptied whole. The mount stays, and its registry answers again.
must "the wipe empties the cache's dataset past the mark" wipes_past_the_mark "$cache" ws/registry/cache
must "the cache's registry answers again, with the repository gone" bash -c \
    "$(declare -f waits answers); waits 60 answers 14400 && [ \"\$(curl --silent --max-time 10 --output /dev/null --write-out '%{http_code}' http://127.0.0.1:14400/v2/ci/cache/tags/list)\" = 404 ]"
must "the wipe empties the mirrors' dataset past the mark" wipes_past_the_mark /var/lib/registry/mirrors ws/registry/mirrors
must "each mirror answers again" bash -c "$(declare -f waits answers); waits 60 answers 14401 && waits 60 answers 14402 && waits 60 answers 14403"
