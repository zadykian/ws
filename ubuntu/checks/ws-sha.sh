# shellcheck shell=bash
# forks-life.sh's probe of whether a fork holds the host's ws. forks-life.sh sources the file and
# never runs it. sameWS of e2e/host repeats it in Go for CI, so a change goes to both.

# host_sha and fork_sha print the SHA-256 of ws on the host and in the fork $1.
host_sha() { sha256sum /usr/local/bin/ws | cut -d' ' -f1; }
fork_sha() { incus exec "$1" -- sha256sum /usr/local/bin/ws | cut -d' ' -f1; }

# same_ws succeeds where the fork $1 holds the host's ws.
same_ws() { [ "$(fork_sha "$1")" = "$(host_sha)" ]; }
