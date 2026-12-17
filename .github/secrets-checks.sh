#!/bin/bash
# The host job's cases of the secrets task's refusals and plan, as root on the host
# (.github/workflows/README.md#the-host-job). secrets-key-checks.sh runs them with its work and
# seed. Output goes to the work's out for its leak check, and a new value to its values.
set -euo pipefail

work=$1
seed=$work/seed
host=$(hostname)
cred=/etc/credstore.encrypted/ws-git-tokens
setup=(/usr/local/bin/ws ubuntu host setup --in-place --secrets)
hint='ws macos secrets add HOST'
send='ws macos servers enroll --server NAME'
# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

fnox=$(mise -C /opt/ws/ubuntu/host which fnox)
fx() {
    env -C "$seed" FNOX_CONFIG_DIR="$work/fnox" FNOX_DAEMON=off "$fnox" "$@" >/dev/null
}
gs() {
    GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 git -C "$seed" -c user.name=ci \
        -c user.email=ci@ws.invalid -c commit.gpgsign=false "$@"
}
publish() {
    gs add -A
    gs commit -q -m "$1"
    gs push -q origin main
}
task() {
    "$(dirname "$0")/warnings-check.sh" -- "${setup[@]}" "$@" </dev/null 2>&1 | tee -a "$work/out"
    return "${PIPESTATUS[0]}"
}
# git_value seeds git's tokens with a new value, masked, which joins the values.
git_value() {
    local v
    v=$(openssl rand -hex 16)
    echo "::add-mask::$v"
    printf '%s\n' "$v" >>"$work/values"
    printf '["https://git.ws.invalid"]\ntoken = "%s"' "$v" | fx -P "$host" set WS_GIT_TOKENS --provider host
}
# refusal NAME TEXT [ENV...]: the task fails, says TEXT, and keeps the credential's bytes.
refusal() {
    local name=$1 text=$2 sum out
    shift 2
    sum=$(sha256sum "$cred")
    if out=$(env "$@" "${setup[@]}" </dev/null 2>&1); then
        fail "$name: the task ran"
    fi
    printf '%s\n' "$out" >>"$work/out"
    grep -qF -- "$text" <<<"$out" || fail "$name: the task never says '$text'"
    [ "$sum" = "$(sha256sum "$cred")" ] || fail "$name: the credential changed"
    echo "ok: $name"
}

must "the clone is root's 700" test "$(stat -c '%U %a' /var/lib/ws/secrets)" = 'root 700'
git_value
publish "ci: change git's tokens"
# A plan through the task exits 2 where a run would change the credential, as the bootstrap's does.
# mise ends it with its line of a task that exits other than 0, which the warnings check would
# count, so this plan runs outside the check.
sum=$(sha256sum "$cred")
status=0
out=$(NO_COLOR=1 "${setup[@]}" --plan </dev/null 2>&1) || status=$?
printf '%s\n' "$out" >>"$work/out"
must "a plan through the task exits 2 on the new value" test "$status" = 2
must "mise ends the plan by its line of a failed task" grep -qxF '[secrets] ERROR task failed' <<<"$out"
must "the plan keeps the credential" test "$sum" = "$(sha256sum "$cred")"
must "a run seals the new value" task
must "the run leaves nothing to do" task --plan

# mise's setting locked comes from the tree's mise.toml. MISE_LOCKED=0 turns it off, and the task
# then refuses before it touches the clone.
refusal "a run with locked off is refused" 'unset MISE_LOCKED' MISE_LOCKED=0
touch /var/lib/ws/secrets/fnox.local.toml
refusal "a file of the clone's own is refused" 'holds changes of its own'
rm /var/lib/ws/secrets/fnox.local.toml
ssh-keygen -q -t ed25519 -N '' -C other -f "$work/other"
printf '[providers.host]\ntype = "age"\n\n[providers.host.recipients]\n%s = "%s"\n' \
    "$host" "$(cut -d' ' -f1,2 "$work/other.pub")" >"$seed/fnox.$host.toml"
git_value
publish "ci: encrypt the profile to another key"
refusal "a profile that the secrets key can't open names the add" "$hint"
gs revert --no-edit HEAD >/dev/null
gs push -q origin main
fleet=/var/lib/ws/secrets-key/fleet.cred
mv "$fleet" "$fleet.aside"
refusal "a host with no fleet key names its command" "$send"
mv "$fleet.aside" "$fleet"
# With no profile the task runs on the shared values alone, so the profile's own credentials go.
gs mv "fnox.$host.toml" fnox.other.toml
publish "ci: rename the profile"
must "a repository with no profile runs the shared values" task
must "a run with no profile removes the host's own credentials" test ! -e "$cred"
gs revert --no-edit HEAD >/dev/null
gs push -q origin main
must "a run after the refusals runs" task
must "a plan after the refusals leaves nothing to do" task --plan

# The VPN's values, shared and made up. The task writes their file where WS_VPN is true and
# WS_VPN_SSWAN is set, and removes it otherwise. The two turn the VPN on, which this runner cannot
# bring up, so no task runs while the file stands under WS_VPN: true.
vpn=/etc/ws/vpn.yml
cp -p /etc/ws/values.yml "$work/host-values.yml"
printf 'WS_VPN: true\n' >>/etc/ws/values.yml
vpn_values() {
    printf %s "$1" | fx set WS_VPN_DNS --provider age
    printf %s "$2" | fx set WS_VPN_DOMAINS --provider age
    printf %s "$3" | fx set WS_VPN_FLOORS --provider age
    printf %s "$4" | fx set WS_VPN_SSWAN --provider age
    publish "ci: set the VPN's values"
}
vpn_values 198.51.100.53 example.internal 198.51.100.0/24 ''
must "a run with the values and no .sswan runs" task
must "no .sswan writes no file of the VPN's values" test ! -e "$vpn"
must "a plan with the values and no .sswan leaves nothing to do" task --plan
# vpn_write run|plan runs or plans the write in the env of the task's run: a .sswan and the values.
# Each is made up where the caller sets no WS_VPN_ of its own.
vpn_write() {
    local plan=()
    [ "$1" != plan ] || plan=(--plan)
    MISE_TASK_NAME=secrets WS_VPN_SSWAN=${WS_VPN_SSWAN-sswan} WS_VPN_DNS=${WS_VPN_DNS-198.51.100.53} \
        WS_VPN_DOMAINS=${WS_VPN_DOMAINS-example.internal} WS_VPN_FLOORS=${WS_VPN_FLOORS-198.51.100.0/24} \
        /usr/local/bin/ws ubuntu host ikeward values "${plan[@]}" 2>&1 | tee -a "$work/out"
    return "${PIPESTATUS[0]}"
}
# vpn_refused NAME TEXT: the write fails, says TEXT, and keeps the VPN's file.
vpn_refused() {
    local out
    if out=$(vpn_write run); then
        fail "$1: the write ran"
    fi
    grep -qF -- "$2" <<<"$out" || fail "$1: the write never says '$2'"
    [ "$sum" = "$(sha256sum "$vpn")" ] || fail "$1: the VPN's file changed"
    echo "ok: $1"
}
must "a plan of the write exits 2" exits 2 vpn_write plan
must "the plan writes no file of the VPN's values" test ! -e "$vpn"
must "a .sswan with the values writes their file" vpn_write run
must "the VPN's file is root's 600" test "$(stat -c '%U %a' "$vpn")" = 'root 600'
must "the VPN's file holds the floor" grep -qxF 'WS_VPN_FLOORS: [198.51.100.0/24]' "$vpn"
must "a plan of the write after it leaves nothing to do" vpn_write plan
sum=$(sha256sum "$vpn")
must "the values' command outside the task runs" /usr/local/bin/ws ubuntu host ikeward values
must "a run outside the task keeps the VPN's file" test "$sum" = "$(sha256sum "$vpn")"
WS_VPN_FLOORS='198.51.100.0/24 100.100.0.0/16' vpn_refused "a floor over the tailnet is refused" \
    "overlaps the tailnet's range"
WS_VPN_DOMAINS='' vpn_refused "a .sswan with no domain is refused" "at least one domain in WS_VPN_DOMAINS"
# No WS_VPN turns the VPN off: the task removes the file, with a .sswan in the secrets.
cp -p "$work/host-values.yml" /etc/ws/values.yml
vpn_values 198.51.100.53 example.internal 198.51.100.0/24 sswan
must "a run with no WS_VPN runs" task
must "no WS_VPN removes the VPN's file" test ! -e "$vpn"
must "a plan with no WS_VPN leaves nothing to do" task --plan
vpn_values '' '' '' ''
must "a run with empty values runs" task
must "empty values leave no VPN's file" test ! -e "$vpn"
must "a plan after the VPN's cases leaves nothing to do" task --plan
