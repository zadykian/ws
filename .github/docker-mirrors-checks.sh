#!/bin/bash
# The host job's cases of Docker's image store in ci, run in ci by guest-checks.sh
# (.github/workflows/host.md). Docker takes the containerd image store, which reads the hosts.toml
# of each mirror that the host pushed (ubuntu/roles/docker/README.md#the-image-store-and-the-mirrors).
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

must "ci's Docker takes the containerd image store" bash -c \
    "docker info --format '{{ .DriverStatus }}' | grep -q io.containerd.snapshotter.v1"
must "ci holds a hosts.toml a mirror" bash -c \
    "grep -qF 'http://127.0.0.1:14402' /etc/docker/certs.d/ghcr.io/hosts.toml && grep -qF 'https://registry-1.docker.io' /etc/docker/certs.d/docker.io/hosts.toml"
