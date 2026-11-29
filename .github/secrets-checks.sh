#!/bin/bash
# The server job's cases of the secrets task, as root on the runner that server-checks.sh set up
# (.github/workflows/server.md). A bare repository on disk stands in for GitHub's, and the
# runner's host key opens its values, as a server's does. Each refusal keeps the secret file, and
# no output of the task's holds a value. Then the files that the roles' inputs write.
set -euo pipefail

# The runner's sudo keeps the runner's XDG_CONFIG_HOME, which would send gh to the runner's home.
unset XDG_CONFIG_HOME
export HOME=/root
check=$(cd "$(dirname "$0")" && pwd)/warnings-check.sh
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
seed=$work/seed
file=/etc/ws-ci-secrets

fail() {
    echo "::error::$*"
    exit 1
}

must() {
    local name=$1
    shift
    "$@" || fail "$name"
    echo "ok: $name"
}

refused() {
    local name=$1
    shift
    ! "$@" || fail "$name"
    echo "ok: $name"
}

# The repository, which the runner's own mise files point the task at. mise.local.toml is
# a file that git ignores. mise.secrets.toml loads under the env secrets alone, as
# a role's does: two inputs, one shared and one of the profile, make one file of root's.
printf '\n[env]\nWS_SECRETS_REPO = "%s"\n' "$work/secrets.git" >>/opt/ws/mise.local.toml
cat >/opt/ws/mise.secrets.toml <<'TOML'
# CI's inputs of the secrets task, which .github/secrets-checks.sh writes: never committed.
[bootstrap.secrets]
WS_CI_SHARED = { env = "WS_CI_SHARED", allow_empty = true }
WS_CI_HOST = { env = "WS_CI_HOST", allow_empty = true }

[bootstrap.files."/etc/ws-ci-secrets"]
template = true
owner = "root"
group = "root"
mode = "0600"
content = '{{ secret(name="WS_CI_SHARED") }} {{ secret(name="WS_CI_HOST") }}'
TOML
mise trust /opt/ws/mise.local.toml
mise trust /opt/ws/mise.secrets.toml

# The seed, as the Mac's init writes it. The host key is a recipient of the shared values, and of
# its profile's, which a provider of its own encrypts. No config of root's takes part.
host=$(hostname)
fnox=$(mise -C /opt/ws/ubuntu/guest which fnox)
mkdir "$work/fnox"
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
# profile KEY writes the profile of the host, with KEY, an ssh .pub, its one recipient.
profile() {
    printf '[providers.host]\ntype = "age"\n\n[providers.host.recipients]\n%s = "%s"\n' \
        "$host" "$(cut -d' ' -f1,2 "$1")" >"$seed/fnox.$host.toml"
}
# value NAME PROVIDER [-P HOST] seeds NAME with a new value, which it prints, masked in the log.
# With wrap, a printf format, NAME takes the value in its place, as a TOML input needs.
values=()
value() {
    local name=$1 provider=$2 v
    shift 2
    v=$(openssl rand -hex 16)
    echo "::add-mask::$v" >&2
    values+=("$v")
    # shellcheck disable=SC2059 # wrap is the caller's format, with the value's place in it.
    printf "${wrap:-%s}" "$v" | fx "$@" set "$name" --provider "$provider"
    printf %s "$v"
}
git init -q --bare -b main "$work/secrets.git"
git init -q -b main "$seed"
gs remote add origin "$work/secrets.git"
cat >"$seed/fnox.toml" <<TOML
root = true
if_missing = "error"

[providers.age]
type = "age"

[providers.age.recipients]
$host = "$(cut -d' ' -f1,2 /etc/ssh/ssh_host_ed25519_key.pub)"
TOML
profile /etc/ssh/ssh_host_ed25519_key.pub
value WS_CI_SHARED age >"$work/shared"
value WS_CI_HOST host -P "$host" >"$work/host"
# Each input that mise lists and fnox.toml lacks is declared there empty, as the Mac's init
# declares each. WS_CI_HOST is too, so the file's check proves that the profile's value wins
# under -P, as a server's own value must.
inputs=$(mise -C /opt/ws/ubuntu/guest -E ws,secrets bootstrap secrets status --json | jq -r '.[].env')
for name in $inputs; do
    grep -qE "^$name *=" "$seed/fnox.toml" || fx set "$name" --provider age </dev/null
done
publish "ci: seed the secrets"

# The runbook's form of a run under the secrets, on the tree in place, as the job's own run of
# the bootstrap has it. Its task, the secrets', clones on the first run.
setup=(/usr/local/bin/ws ubuntu guest setup --in-place --secrets)
# task runs the secrets task by setup, with its --plan or no argument, and keeps its output in
# $work/out. boot runs the bootstrap without the env secrets, and keeps its output there too.
task() {
    "$check" -- "${setup[@]}" "$@" </dev/null 2>&1 | tee -a "$work/out"
    return "${PIPESTATUS[0]}"
}
boot() {
    "$check" -- mise -C /opt/ws/ubuntu/guest bootstrap "$@" </dev/null 2>&1 | tee -a "$work/out"
    return "${PIPESTATUS[0]}"
}
holds() { [ "$(cat "$file")" = "$(cat "$work/shared") $(cat "$work/host")" ]; }

must "the first run clones the repository and runs the bootstrap" task
must "the file holds both values" holds
must "the file is root's 600" test "$(stat -c '%U %a' "$file")" = 'root 600'
must "the clone is root's 700" test "$(stat -c '%U %a' /var/lib/ws/secrets)" = 'root 700'
must "the first run through the task leaves nothing to do" task --plan
must "a plan without the env keeps the file" boot plan --detailed-exitcode
value WS_CI_SHARED age >"$work/shared"
publish "ci: change the shared value"
# A plan through the task exits 2 where a run would change the file, as the bootstrap's does. mise
# ends it with its line of a task that exits other than 0, which the warnings check would count, so
# this plan runs outside the check.
sum=$(sha256sum "$file")
status=0
out=$(NO_COLOR=1 "${setup[@]}" --plan </dev/null 2>&1) ||
    status=$?
printf '%s\n' "$out" | tee -a "$work/out"
must "a plan through the task exits 2 on the new value" test "$status" = 2
must "mise ends the plan by its line of a failed task" grep -qxF '[secrets] ERROR task failed' <<<"$out"
must "the plan keeps the file" test "$sum" = "$(sha256sum "$file")"
must "the second run writes the new value" task
must "the file holds the new value" holds
must "the second run through the task leaves nothing to do" task --plan

# refusal NAME TEXT: the task fails, says TEXT, and keeps the file's bytes.
refusal() {
    local sum out
    sum=$(sha256sum "$file")
    if out=$("${setup[@]}" </dev/null 2>&1); then
        fail "$1: the task ran"
    fi
    printf '%s\n' "$out" | tee -a "$work/out"
    grep -qF -- "$2" <<<"$out" || fail "$1: the task never says '$2'"
    [ "$sum" = "$(sha256sum "$file")" ] || fail "$1: the file changed"
    echo "ok: $1"
}
hint='ws macos secrets add NAME'
# mise's setting locked comes from the tree's mise.toml. MISE_LOCKED=0 turns it off, and the task
# then refuses before it touches the clone.
sum=$(sha256sum "$file")
if out=$(MISE_LOCKED=0 "${setup[@]}" </dev/null 2>&1); then
    fail "a run with locked off: the task ran"
fi
printf '%s\n' "$out" | tee -a "$work/out"
grep -qF -- 'ws ubuntu guest setup --secrets' <<<"$out" || fail "a run with locked off: the task never names setup"
[ "$sum" = "$(sha256sum "$file")" ] || fail "a run with locked off: the file changed"
echo "ok: a run with locked off is refused"
touch /var/lib/ws/secrets/fnox.local.toml
refusal "a file of the clone's own is refused" 'holds changes of its own'
rm /var/lib/ws/secrets/fnox.local.toml
ssh-keygen -q -t ed25519 -N '' -C other -f "$work/other"
profile "$work/other.pub"
value WS_CI_HOST host -P "$host" >/dev/null
publish "ci: encrypt the profile to another key"
refusal "a profile that the host key can't open names the add" "$hint"
gs revert --no-edit HEAD >/dev/null
gs push -q origin main
gs mv "fnox.$host.toml" fnox.other.toml
publish "ci: rename the profile"
refusal "a repository with no profile names the add" "$hint"
gs revert --no-edit HEAD >/dev/null
gs push -q origin main
must "a run after the refusals runs" task
must "the file holds both values after the refusals" holds
must "a plan after the refusals leaves nothing to do" task --plan

# The files that the roles' inputs write: root's 600, under ws's header
# (ubuntu/roles/frame/README.md#secret-inputs). mise writes git's, and otelcol's unit claude.env.
# The seed leaves their inputs empty, so none is there yet. gh's token is in gh's login alone.
header='# Written by github.com/zadykian/ws, whose next run replaces any change made here.'
secret_files=(/etc/ws/git-tokens.toml /etc/otelcol-contrib/claude.env)
none() {
    local f
    for f in "$@"; do [ ! -e "$f" ] || return 1; done
}
# kept prints the files' sums and modes, and gh's login's, which a run without the env keeps.
kept_files=("${secret_files[@]}" /root/.config/gh/hosts.yml)
kept() { sha256sum "${kept_files[@]}" && stat -c '%n %a %U %G' "${kept_files[@]}"; }
must "no file is there while its input is empty" none "${secret_files[@]}"
value WS_GITHUB_TOKEN age >"$work/gh"
wrap=$'["https://git.invalid"]\ntoken = "%s"\nusername = "ci"\n' value WS_GIT_TOKENS age >"$work/git"
# The endpoint is of a host that resolves nowhere, which otelcol's check takes as a remote.
wrap='https://ci-%s.invalid:4317' value OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT age >"$work/otel"
# endpoint prints the input's value, for a comparison alone.
endpoint() { printf 'https://ci-%s.invalid:4317' "$(cat "$work/otel")"; }
publish "ci: give gh and git a token, and otelcol an endpoint"
# GitHub refuses a dummy token, so root's gh holds it as a login with it would. gh's unit
# then compares it with the input, and where they differ, logs in again and fails.
sh -c 'umask 077 && mkdir -p ~/.config/gh && cat >~/.config/gh/hosts.yml' <<YAML
github.com:
    users:
        ci:
            oauth_token: $(cat "$work/gh")
    git_protocol: https
    user: ci
    oauth_token: $(cat "$work/gh")
YAML
# The shell's file and gh's of old, which a run removes where ws wrote them.
printf '%s\nexport OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT=x\n' "$header" >/etc/ws/env
printf '%s\nold\n' "$header" >/etc/ws/gh-token
must "a run writes git's and otelcol's files" task
must "the run removes the /etc/ws/env that ws wrote" test ! -e /etc/ws/env
must "the run removes the /etc/ws/gh-token that ws wrote" test ! -e /etc/ws/gh-token
for f in "${secret_files[@]}"; do
    must "$f is root's 600" test "$(stat -c '%a %U %G' "$f")" = '600 root root'
    must "$f opens with ws's header" test "$(head -n 1 "$f")" = "$header"
done
# The endpoint's line is compared, never printed.
must "claude.env sets the endpoint" cmp -s <(tail -n 1 /etc/otelcol-contrib/claude.env) \
    <(printf 'OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT=%s\n' "$(endpoint)")
# credential asks root's git for git.invalid's credential, as a clone would. Its answer is
# compared, never printed.
credential() {
    local out
    out=$(printf 'protocol=https\nhost=git.invalid\n\n' |
        GIT_TERMINAL_PROMPT=0 git credential fill 2>/dev/null) &&
        grep -qx 'username=ci' <<<"$out" &&
        grep -qxF -f <(printf 'password=%s\n' "$(cat "$work/git")") <<<"$out"
}
must "root's git gets the token through ws's program" credential
must "the run with the two files leaves nothing to do" task --plan
sums=$(kept)
must "a run without the env runs" boot
must "a run without the env keeps the two files and gh's login" test "$sums" = "$(kept)"
must "a plan without the env leaves nothing to do" boot plan --detailed-exitcode

# A file at git's path that ws didn't write stops the run under the env, which keeps it. A run
# without the env loads no guard of mise's, so it keeps the file, which git's units read. It holds
# the input's table, so that run changes nothing.
git_file=/etc/ws/git-tokens.toml
(umask 077 && printf '# by hand\n["https://git.invalid"]\ntoken = "%s"\nusername = "ci"\n' \
    "$(cat "$work/git")" >"$git_file")
must "a run without the env runs by the file by hand" boot
must "a run without the env keeps the file by hand" grep -qx '# by hand' "$git_file"
refusal "a file by hand at git's path stops the run" "$git_file: not written by ws"
must "the refused run keeps the file by hand" grep -qx '# by hand' "$git_file"
rm "$git_file"
must "a run after the file by hand writes git's file again" task
must "git's file opens with ws's header again" test "$(head -n 1 "$git_file")" = "$header"
must "root's git gets the token again" credential

fx set WS_GITHUB_TOKEN --provider age </dev/null
fx set WS_GIT_TOKENS --provider age </dev/null
fx set OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT --provider age </dev/null
publish "ci: empty the three inputs"
must "a run with the three inputs empty runs" task
must "an empty input removes its file" none "${secret_files[@]}"
must "the run without the files leaves nothing to do" task --plan

refused "the task's output holds a value" grep -qF -f <(printf '%s\n' "${values[@]}") "$work/out"
