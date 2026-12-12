#!/bin/bash
# The host job's cases of Docker's image store, run in main by guest-checks.sh
# (ubuntu/roles/docker/README.md#the-image-store-and-the-mirrors).
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

must "main's Docker takes the containerd image store" bash -c \
    "docker info --format '{{ .DriverStatus }}' | grep -q io.containerd.snapshotter.v1"
must "main holds a hosts.toml a mirror" bash -c \
    "grep -qF 'http://127.0.0.1:14402' /etc/docker/certs.d/ghcr.io/hosts.toml && grep -qF 'https://registry-1.docker.io' /etc/docker/certs.d/docker.io/hosts.toml"
