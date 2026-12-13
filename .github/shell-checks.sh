#!/bin/bash
# The host job's cases of the shell role, run as root in main after setup
# (.github/workflows/README.md#the-host-job).
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

# The shell's line refuses a link at ~/.bashrc. A dry run is enough, as the refusal is in the plan.
mv /root/.bashrc /root/.bashrc.orig
ln -s /etc/hostname /root/.bashrc
# ws unit picks its side by the directory mise runs in, so the call runs in the guest's.
if out=$(cd /opt/ws/ubuntu/guest && ws unit write --dry-run file/shell-bashrc-line 2>&1); then
    fail "ws unit write planned through a link at ~/.bashrc"
fi
must "a link at ~/.bashrc is refused" grep -q 'is a link to /etc/hostname' <<<"$out"
rm /root/.bashrc
mv /root/.bashrc.orig /root/.bashrc

# starship warns of a key it does not know on stderr and still exits 0, so the case fails on any
# warning. It reads the config that ws's bashrc names, by the link of the shell role.
config=$(sed -n 's/^export STARSHIP_CONFIG=//p' /etc/ws/bashrc)
must "ws's bashrc names starship's config, which ws wrote" test -f "$config"
warnings=$(STARSHIP_CONFIG=$config /usr/local/bin/starship print-config 2>&1 >/dev/null)
[ -z "$warnings" ] || echo "$warnings"
must "starship reads ws's config with no warning" test -z "$warnings"
version=$(/usr/local/bin/starship --version | sed -n '1s/^starship //p')
must "starship runs the version that its link names" test "$(readlink /usr/local/bin/starship)" = \
    "/root/.local/share/mise/installs/github-starship-starship/$version/starship"
