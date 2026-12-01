#!/bin/bash
# The host job's cases of the secrets task's refusals and plan, as root on the host. secrets-key-checks
# runs them with its work and seed (.github/workflows/host.md). Each refusal keeps the clone
# and the credential. Output goes to the work's out for its leak check, a new value to its values.
set -euo pipefail

work=$1
seed=$work/seed
host=$(hostname)
cred=/etc/credstore.encrypted/ws-git-tokens
setup=(/usr/local/bin/ws ubuntu host setup --in-place --secrets)
hint='ws macos secrets add HOST'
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
refusal "a run with locked off is refused" 'ws ubuntu host setup --secrets' MISE_LOCKED=0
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
gs mv "fnox.$host.toml" fnox.other.toml
publish "ci: rename the profile"
refusal "a repository with no profile names the add" "$hint"
gs revert --no-edit HEAD >/dev/null
gs push -q origin main
must "a run after the refusals runs" task
must "a plan after the refusals leaves nothing to do" task --plan
