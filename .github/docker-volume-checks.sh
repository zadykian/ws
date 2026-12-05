#!/bin/bash
# The host job's cases of ci's Docker volume, as root on the host, after ci runs
# (.github/workflows/host-docker.md). They check the volume's device, its reservation and its mount,
# that Docker runs a container whose image lands on it, and that a snapshot of ci leaves it out.
# Usage: docker-volume-checks.sh IMAGE
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

image=$1
dataset=ws/custom/default_ci-docker
blobs=/var/lib/docker/containerd/io.containerd.content.v1.content/blobs/sha256
snapshot=ws-docker-check

# volume_snapshots lists the volume's snapshots by Incus and by ZFS, which print nothing for none.
volume_snapshots() {
    incus storage volume snapshot list ws ci-docker --format csv || return
    zfs list -H -t snapshot -r "$dataset" || return
}
trap 'incus snapshot delete ci "$snapshot" 2>/dev/null || true' EXIT

must "ci's device docker mounts its volume at Docker's data" test \
    "$(incus config device get ci docker source) $(incus config device get ci docker path)" = "ci-docker /var/lib/docker"
must "the volume holds its size as refquota and refreservation" \
    bash -c "[ \"\$(zfs get -Hp -o value refquota,refreservation $dataset | sort -u)\" = 8589934592 ]"
must "ci mounts the volume at /var/lib/docker" incus exec ci -- mountpoint -q /var/lib/docker
must "a container runs in ci" incus exec ci -- docker run --rm "$image" true
must "the image's blobs are on the volume" incus exec ci -- bash -c "ls $blobs | grep -q ."
must "a snapshot of ci is made" incus snapshot create ci "$snapshot"
must "the snapshot holds the root" zfs list -H "ws/containers/ci@snapshot-$snapshot"
must "no snapshot holds the volume" bash -c "$(declare -f volume_snapshots)
    dataset=$dataset
    snapshots=\$(volume_snapshots) && [ -z \"\$snapshots\" ]"
must "the snapshot is deleted" incus snapshot delete ci "$snapshot"
