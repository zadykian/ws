# shellcheck shell=bash
# The probe that forks-life.sh and CI's fork cases share: whether a fork holds the host's ws. Each
# sources the file and never runs it. It has no pass, fail or must, which the two sides keep apart.

# host_sha and fork_sha print the SHA-256 of ws on the host and in the fork $1.
host_sha() { sha256sum /usr/local/bin/ws | cut -d' ' -f1; }
fork_sha() { incus exec "$1" -- sha256sum /usr/local/bin/ws | cut -d' ' -f1; }

# same_ws succeeds where the fork $1 holds the host's ws.
same_ws() { [ "$(fork_sha "$1")" = "$(host_sha)" ]; }
