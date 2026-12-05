#!/bin/bash
# Runs the fork cases of the host job, NN-*.sh beside it, as root after the first setup
# (.github/workflows/host-forks.md#the-fork-cases). Each takes the host as the one before left it.
# The first that fails stops the rest, and prints the service's journal since the case began, as
# the service names a failure of its own there alone.
set -euo pipefail

for case in "$(dirname "$0")"/[0-9][0-9]-*.sh; do
    echo "::group::${case##*/}"
    began=$(date +%s)
    if ! bash "$case"; then
        echo "::endgroup::"
        echo "::group::ws-forks.service since ${case##*/} began"
        journalctl --no-pager -n 400 --since "@$began" -u ws-forks.service || true
        echo "::endgroup::"
        exit 1
    fi
    echo "::endgroup::"
done
