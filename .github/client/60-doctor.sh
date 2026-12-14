#!/bin/bash
# ws macos doctor after setup: the values and the agent's keys must pass. The runner holds no
# tailnet login and no server that answers ssh, so a mise file of the job's skips those two checks.

set -eo pipefail

fail=0
# error MESSAGE... prints an ::error:: line, and fails the case at its end.
error() {
    echo "::error::$*"
    fail=1
}

# An entry of the same name replaces the role's whole, and an os that leaves macOS out skips it.
# The file is root's and 0644, as the rest of the tree.
local_file=/opt/ws/macos/mise.local.toml
trap 'sudo rm -f "$local_file"' EXIT
for name in tailnet servers; do
    printf '[doctor.checks.%s]\ndescription = "%s, which the runner cannot reach"\nrun = "false"\n' "$name" "$name"
    printf 'hint = "none on the runner"\ntimeout = "1s"\nos = ["windows"]\n\n'
done | sudo tee "$local_file" >/dev/null
sudo chown root:wheel "$local_file"
sudo chmod 644 "$local_file"

status=0
out=$(cd / && ws macos doctor --json) || status=$?
printf '%s\n' "$out"
[ "$status" = 0 ] || error "ws macos doctor --json exited $status, not 0"
for want in values=pass agent=pass tailnet=skipped servers=skipped; do
    printf '%s\n' "$out" | jq -e --arg n "${want%=*}" --arg s "${want#*=}" \
        'any(.checks[]; .name == $n and .status == $s)' >/dev/null ||
        error "the doctor's check ${want%=*} is not ${want#*=}"
done
exit "$fail"
