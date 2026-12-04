#!/bin/bash
# The fork cases of the service's first part. It runs and holds ci's end as the handle says. A guest
# and the host list no fork. A frame past the bound closes the connection. The service restarts
# last, and its restart waits for the ready signal, so ci reaches it again.
set -euo pipefail

# shellcheck source=.github/fork/lib.sh
. "$(dirname "$0")/lib.sh"

dir=/run/ws/guests/ci

must "ws-forks.service is active" systemctl is-active --quiet ws-forks.service
must "the plan is empty beside the service" bash -c "/usr/local/bin/ws ubuntu host setup --plan </dev/null"
must "the service holds WS_FORKS's running" bash -c "[ \"\$(/usr/local/bin/ws ubuntu host forks reload | grep -c 'running 4, total 16, depth 2')\" = 1 ]"
must "ci's device fork connects to its own directory as its id" bash -c "$(declare -f fork_device)
    [ \"\$(fork_device connect)\" = unix:$dir/fork.sock ] &&
    [ \"\$(fork_device security.uid)\" = 900001 ] && [ \"\$(fork_device security.gid)\" = 900001 ]"
must "ci's device fork makes its socket in the guest root's alone, at 0600" bash -c "$(declare -f fork_device)
    [ \"\$(fork_device uid)\" = 0 ] && [ \"\$(fork_device gid)\" = 0 ] && [ \"\$(fork_device mode)\" = 0600 ]"
must "ci's socket of the service is open to all and root's" test "$(stat -c '%a %u' $dir/fork.sock)" = '666 0'
must "ci's directory still admits its id alone" test "$(stat -c '%a %u %g' $dir)" = '710 0 900001'
must "ci lists no fork" bash -c "$(declare -f guest_fork call)
    [ -z \"\$(guest_fork list)\" ]"
must "the host lists no fork" bash -c "$(declare -f host_forks call)
    [ -z \"\$(host_forks list)\" ]"
# python3 is cloud-init's, so ci's image has it. A frame whose length is past the bound must close
# the connection at once. The service cuts an idle one after 10 seconds, so a wait of 5 tells them
# apart.
oversize='import socket, struct
s = socket.socket(socket.AF_UNIX)
s.settimeout(5)
s.connect("/var/lib/ws/handles/fork.sock")
s.sendall(struct.pack(">BI", 1, 0x7fffffff))
try:
    assert s.recv(1) == b"", "the service kept the connection"
except ConnectionResetError:
    pass'
must "a frame past the bound closes the connection" call incus exec ci -- python3 -c "$oversize"
must "the service restarts" systemctl restart ws-forks.service
must "ci lists no fork after the restart" bash -c "$(declare -f guest_fork call)
    [ -z \"\$(guest_fork list)\" ]"
