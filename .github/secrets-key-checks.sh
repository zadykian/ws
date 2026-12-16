#!/bin/bash
# The host job's cases of the secrets key and the secrets task, as root on the host
# (.github/workflows/README.md#the-host-job). A bare repository on disk stands in for GitHub's. Its
# values are made up, each masked, and no output of the task's may hold one. Its argument is an
# age-keygen, which makes the fleet key.
set -euo pipefail

export HOME=/root
keygen=$1
check=$(cd "$(dirname "$0")" && pwd)/warnings-check.sh
work=$(mktemp -d)
seed=$work/seed
local=/opt/ws/mise.local.toml
pub=/var/lib/ws/secrets-key/secrets-key.pub
creds=/etc/credstore.encrypted
reset=ubuntu/runbook.md#the-keys-reset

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

[ ! -e "$local" ] || fail "$local stands before the cases"
# mise.local.toml points the task at the bare repository, which the trap removes with the work.
unit=ws-secrets-fetch.service
trap 'rm -rf -- "$work" "$local"' EXIT
printf '[env]\nWS_SECRETS_REPO = "%s"\n' "$work/secrets.git" >"$local"
mise trust "$local"

host=$(hostname)
recipient=$(cat "$pub")
# The fleet key opens fnox.toml, and the secrets key the host's profile alone, as the Mac keeps them.
"$keygen" -o "$work/fleet" 2>/dev/null
fleet=$(grep -- '^AGE-SECRET-KEY-' "$work/fleet")
echo "::add-mask::$fleet"
fleet_recipient=$("$keygen" -y "$work/fleet")
fnox=$(mise -C /opt/ws/ubuntu/host which fnox)
mkdir "$work/fnox"
fx() {
    env -C "$seed" FNOX_CONFIG_DIR="$work/fnox" FNOX_DAEMON=off "$fnox" "$@" >/dev/null
}
gs() {
    GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 git -C "$seed" -c user.name=ci \
        -c user.email=ci@ws.invalid -c commit.gpgsign=false "$@"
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
fleet = "$fleet_recipient"
TOML
printf '[providers.host]\ntype = "age"\n\n[providers.host.recipients]\n%s = "%s"\n' \
    "$host" "$recipient" >"$seed/fnox.$host.toml"
# The host's values sit in its profile, as the Mac's add keeps them.
other=$(openssl rand -hex 16)
echo "::add-mask::$other"
git_tokens=$(printf '["https://git.ws.invalid"]\ntoken = "%s"' "$other")
# The App's key, as GitHub issues one: PKCS#1, so its value holds newlines, which each step keeps.
# GitHub masks a line at a time, so each line of its body is masked, and no line of the values
# is a PEM's fence.
key=$(openssl genrsa -traditional 2048 2>/dev/null)
body=$(grep -v -- '-----' <<<"$key")
while read -r line; do echo "::add-mask::$line"; done <<<"$body"
# The values, which no output may hold, in a file of the work's: none goes in an argument. No copy
# in main is older than start.
start=$(date +%s)
printf '%s\n' "$other" "$body" "$fleet" >"$work/values"
printf %s "$key" | fx -P "$host" set WS_GITHUB_APP_PRIVATE_KEY --provider host
printf %s "$git_tokens" | fx -P "$host" set WS_GIT_TOKENS --provider host
# otelcol's check takes the endpoint as a remote. claude.env holds it, so no leak case reads it.
endpoint=https://ci-$(openssl rand -hex 8).invalid:4317
echo "::add-mask::$endpoint"
printf '%s\n' "$endpoint" >"$work/endpoint"
printf %s "$endpoint" | fx -P "$host" set OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT --provider host
# The bot's token, of BotFather's form and made up, and a chat. notify.env holds the token on the
# host, so it stays out of the values that the scan of the host's files reads, as the endpoint does.
bot_token="$(shuf -i 100000000-999999999 -n 1):ci$(openssl rand -hex 16)"
echo "::add-mask::$bot_token"
printf '%s\n' "$bot_token" >"$work/telegram"
printf '%s\n' "-100$(shuf -i 1000000000-1999999999 -n 1)" >"$work/chat"
printf %s "$bot_token" | fx -P "$host" set WS_TELEGRAM_TOKEN --provider host
tr -d '\n' <"$work/chat" | fx -P "$host" set WS_TELEGRAM_CHAT --provider host
inputs=$(mise -C /opt/ws/ubuntu/host -E ws,secrets bootstrap secrets status --json | jq -r '.[].env')
# Each input is declared empty in fnox.toml, as the Mac's init declares each, so that the cases
# prove that the profile's value wins under -P.
for name in $inputs; do
    grep -qE "^$name *=" "$seed/fnox.toml" || fx set "$name" --provider age </dev/null
done
# The reviewer's token is shared, as every host's is, so the fleet key alone opens it.
token=$(openssl rand -hex 16)
echo "::add-mask::$token"
printf '%s\n' "$token" >>"$work/values"
printf %s "$token" | fx set WS_REVIEW_CLAUDE_TOKEN --provider age
# The reviewer App's key, shared too and made up as the author's, which review's git proxy loads.
review_key=$(openssl genrsa -traditional 2048 2>/dev/null)
review_body=$(grep -v -- '-----' <<<"$review_key")
while read -r line; do echo "::add-mask::$line"; done <<<"$review_body"
printf '%s\n' "$review_body" >>"$work/values"
printf %s "$review_key" | fx set WS_GITHUB_REVIEW_APP_PRIVATE_KEY --provider age
gs add -A
gs commit -q -m "ci: seed the host's secrets"
gs push -q origin main

plain=(/usr/local/bin/ws ubuntu host setup --in-place)
setup=("${plain[@]}" --secrets)
run() {
    "$check" -- "$@" </dev/null 2>&1 | tee -a "$work/out"
    return "${PIPESTATUS[0]}"
}
task() { run "${setup[@]}" "$@"; }
# opens NAME VALUE: the credential NAME opens to VALUE, compared outside any argument.
opens() {
    cmp -s <(systemd-creds decrypt --name="$1" --newline=no "$creds/$1" -) <(printf %s "$2")
}
sums() { sha256sum /var/lib/ws/secrets-key/secrets-key.cred /var/lib/ws/secrets-key/fleet.cred "$pub" "$creds"/ws-*; }
fingerprint=SHA256:$(printf %s "$recipient" | openssl dgst -sha256 -binary | base64 -w0 | tr -d =)

# Enroll sends the fleet key after the first boot, the identity on standard input alone.
must "the fleet key seals" /usr/local/bin/ws ubuntu host secrets-key fleet <<<"$fleet"
must "the fleet key sent again is unchanged" grep -qxF 'the fleet key is unchanged' \
    <(/usr/local/bin/ws ubuntu host secrets-key fleet <<<"$fleet")
# The DNS token alone may not stay empty: the task names it and changes nothing. A made-up one, of
# Cloudflare's form, then takes the place of the job's, so Caddy renews nothing after this step.
before=$(sums)
if out=$("${setup[@]}" </dev/null 2>&1); then
    fail "an empty DNS token: the run ran"
fi
printf '%s\n' "$out" >>"$work/out"
must "an empty DNS token fails the run, which names it and its page" \
    grep -qE 'the input WS_DNS_TOKEN is empty: .*ubuntu/runbook.md#the-dns-token' <<<"$out"
must "the refused run keeps the secrets key and the credentials" test "$before" = "$(sums)"
must "the refused run leaves Caddy up" systemctl is-active --quiet caddy.service
dns_token=$(openssl rand -hex 20)
echo "::add-mask::$dns_token"
printf '%s\n' "$dns_token" >>"$work/values"
printf %s "$dns_token" | fx set WS_DNS_TOKEN --provider age
gs commit -q -a -m "ci: set the DNS token"
gs push -q origin main
must "the first run under the secrets key runs" task
must "the DNS token opens by the fleet key" opens ws-dns-token "$dns_token"
must "Caddy runs with the new DNS token" cmp -s /run/credentials/caddy.service/ws-dns-token <(printf %s "$dns_token")
must "Caddy keeps its certificate" /usr/local/bin/ws ubuntu host caddy check
must "setup ends by the secrets key's recipient and fingerprint" grep -qxF "secrets key: $recipient $fingerprint" "$work/out"
must "the App's key opens whole, with its newlines" opens ws-github-app-private-key "$key"
must "git's tokens open" opens ws-git-tokens "$git_tokens"
must "a shared value opens by the fleet key" opens ws-review-claude-token "$token"
must "the reviewer App's key opens whole" opens ws-github-review-app-private-key "$review_key"
must "the credentials are root's 600" test "$(stat -c '%U %a' "$creds"/ws-* | sort -u)" = 'root 600'
must "the host holds no file of git's tokens" test ! -e /etc/ws/git-tokens.toml
# claude's metrics, the host's and main's, leave by the host's collector alone. The endpoint's line is
# compared, never printed.
otel=/etc/otelcol-contrib
must "the host's claude.env sets the endpoint" cmp -s <(tail -n 1 "$otel/claude.env") \
    <(printf 'OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT=%s\n' "$endpoint")
must "the host's claude.env is root's 600" test "$(stat -c '%a %U %G' "$otel/claude.env")" = '600 root root'
must "the host's metrics/claude takes both receivers" \
    grep -qxF '      receivers: [otlp, otlp/guests]' <(grep -A 1 -xF '    metrics/claude:' "$otel/config.yaml")
must "main holds no claude.env" incus exec main -- test ! -e "$otel/claude.env"
must "main's config has no exporter of claude's" incus exec main -- bash -c "! grep -qF otlp_grpc/claude $otel/config.yaml"
# The bot's cases, on the file that this run wrote (notify-checks.sh).
bash "$(dirname "$0")/notify-checks.sh" "$work" "$start"
must "the run leaves nothing to do" task --plan
before=$(sums)
must "the second run runs" task
must "the second run keeps the secrets key and the credentials" test "$before" = "$(sums)"
# Once the clone stands, a run without --secrets runs the task too, and removes no credential.
must "a run without --secrets runs" run "${plain[@]}"
must "the run without --secrets keeps the secrets key and the credentials" test "$before" = "$(sums)"
must "a plan without --secrets leaves nothing to do" run "${plain[@]}" --plan
must "the timer is on" systemctl is-enabled --quiet ws-secrets-fetch.timer
out=$(WS_SECRETS_IF_MOVED=1 "${setup[@]}" </dev/null 2>&1) || fail "the timer's run fails where nothing moved"
printf '%s\n' "$out" >>"$work/out"
must "the timer's run stops where nothing moved" grep -qF 'nothing moved' <<<"$out"
# The unit itself starts, by the ws that the job installed, as the cases' own runs do.
in_place() {
    local line
    line=$(systemctl show -P ExecStart "$unit") && grep -qF "argv[]=${setup[*]} ;" <<<"$line"
}
must "the timer's service runs setup in place" in_place
must "the timer's service starts" timeout 300 systemctl start "$unit"
journalctl -u "$unit" -o cat --no-pager >"$work/unit.log"
cat "$work/unit.log" >>"$work/out"
must "the service stops where nothing moved" grep -qF 'nothing moved' "$work/unit.log"
must "the journal keeps the fetch's tokens out" "$(dirname "$0")/journal-checks.sh" "$unit"

# A credential whose bytes changed fails the run, names the reset and stays as the case left it.
cp -p "$creds/ws-github-app-private-key" "$work/sealed"
byte=$(od -An -tu1 -j 64 -N 1 "$creds/ws-github-app-private-key" | tr -d ' ')
# shellcheck disable=SC2059 # the format is the byte's octal escape, one greater.
printf "\\$(printf %03o $(((byte + 1) % 256)))" | dd of="$creds/ws-github-app-private-key" bs=1 seek=64 conv=notrunc status=none
changed=$(sha256sum "$creds/ws-github-app-private-key")
if out=$("${setup[@]}" </dev/null 2>&1); then
    fail "a credential that does not open: the run ran"
fi
printf '%s\n' "$out" >>"$work/out"
must "a credential that does not open names the reset" grep -qF "$reset" <<<"$out"
must "it stays as the case left it" test "$changed" = "$(sha256sum "$creds/ws-github-app-private-key")"
cp -p "$work/sealed" "$creds/ws-github-app-private-key"
must "a run after the first is back runs" task
must "the key opens after it" opens ws-github-app-private-key "$key"
# main's git proxy, by the key that the secrets task sealed (git-proxy-checks.sh).
bash "$(dirname "$0")/git-proxy-checks.sh" "$work/values"
# The task's refusals and its plan, on this seed (secrets-checks.sh).
bash "$(dirname "$0")/secrets-checks.sh" "$work"

# main holds no value in a file changed since start, a process's environment or command line, or its
# journal. scan.sh's mark shows that each reader sees one (ubuntu/checks/README.md).
in_main() { cat "$work/values" "$work/endpoint" "$work/telegram" | incus exec main -- bash /opt/ws/ubuntu/checks/scan.sh "$start"; }
must "main holds no value in its files, its processes or its journal" in_main
# The config is read whole first, so that a failed read fails the case.
config_clean() {
    local config
    config=$(incus config show main --expanded) && ! grep -qF -f "$work/values" -f "$work/endpoint" -f "$work/telegram" <<<"$config"
}
must "main's config holds no value" config_clean
# The values reach no file of the host: root's, the machine's own and ws's. Only files changed
# since start are read, as no copy is older than its value, and -a reads a binary file too. A file
# of 1 GiB or more is skipped, as -a reads ClickHouse's image as one line, and its name is
# printed. A find or a grep that fails fails the case: grep's status 1 is no match, and any other
# is an error. A file that is gone by the grep is no error, as a lock or a temp file may be
# between the find and the grep.
listed=$work/changed
skipped=$work/skipped
find /etc /root /var/lib/ws /opt -ignore_readdir_race -type f -newerct "@$start" \
    \( -size -1024M -fprint0 "$listed" -o -fprint0 "$skipped" \) ||
    fail "find failed in the scan of the host's files"
if grep -qF -f "$work/values" <(cat "$listed" "$skipped" | tr '\0' '\n'); then
    fail "the name of a file of the host holds a value"
fi
tr '\0' '\n' <"$skipped" | sed 's/^/skipped by the 1 GiB cap: /'
status=0
# shellcheck disable=SC2016 # the inner shell expands $0, $@ and $?
leaks=$(xargs -0 -r -a "$listed" sh -c '
    grep -aFl -f "$0" -- "$@" 2>/dev/null
    [ $? -le 1 ] && exit 0
    for f; do
        [ -e "$f" ] || continue
        grep -aFl -f "$0" -- "$f" || [ $? -eq 1 ] || exit 2
    done' "$work/values") || status=$?
[ -z "$leaks" ] || fail "a file of the host holds a value: $leaks"
[ "$status" -eq 0 ] || fail "grep failed in the scan of the host's files"
echo "ok: no file of the host holds a value"
if grep -qF -f "$work/values" -f "$work/endpoint" -f "$work/telegram" "$work/out"; then
    fail "an output of the task's holds a value"
fi
echo "ok: no output of the task's holds a value"
