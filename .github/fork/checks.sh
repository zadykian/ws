#!/bin/bash
# Runs the fork cases of the host job, NN-*.sh beside it, as root after the first setup
# (.github/workflows/host-forks.md#the-fork-cases). Each takes the host as the one before left it.
# The first that fails stops the rest.
set -euo pipefail

for case in "$(dirname "$0")"/[0-9][0-9]-*.sh; do
    echo "::group::${case##*/}"
    bash "$case" || echo "::error::${case##*/} ended with $?"
    echo "::endgroup::"
done
