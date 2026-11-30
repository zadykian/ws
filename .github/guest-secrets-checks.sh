#!/bin/bash
# The host job's cases of what a guest keeps of the secrets, as root in ci, which guest-checks.sh
# runs (.github/workflows/host.md). A guest runs no secrets task: its setup refuses --secrets, and
# its run removes the files that its own task once wrote, but one by hand.
set -euo pipefail

export HOME=/root
# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

setup() { "$(dirname "$0")/warnings-check.sh" -- /usr/local/bin/ws ubuntu guest setup --in-place "$@" </dev/null; }
exits() {
    local want=$1 status=0
    shift
    "$@" || status=$?
    [ "$status" = "$want" ]
}
header='# Written by github.com/zadykian/ws, whose next run replaces any change made here.'
tokens=/etc/ws/git-tokens.toml

status=0
out=$(/usr/local/bin/ws ubuntu guest setup --in-place --secrets </dev/null 2>&1) || status=$?
must "a guest's setup refuses --secrets as an unknown flag" test "$status" = 2
must "the refusal names the flag" grep -qF 'unknown flag: --secrets' <<<"$out"

# The files of old: the clone, git's tokens, the shell's file, gh's token file and claude.env. The
# login of gh held a token too (ubuntu/roles/devtools/README.md#gh).
mkdir -m 700 /var/lib/ws/secrets
touch /var/lib/ws/secrets/fnox.toml
(umask 077 && printf '%s\n["https://git.invalid"]\ntoken = "ci-old"\n' "$header" >"$tokens")
printf '%s\nexport OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT=x\n' "$header" >/etc/ws/env
printf '%s\nold\n' "$header" >/etc/ws/gh-token
printf '%s\nOTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT=https://old.invalid:4317\n' "$header" >/etc/otelcol-contrib/claude.env
sh -c 'umask 077 && mkdir -p ~/.config/gh && cat >~/.config/gh/hosts.yml' <<'YAML'
github.com:
    oauth_token: ci-old-token
    user: ci
YAML
must "the files of old make the plan due" exits 2 setup --plan
must "the setup runs over the files of old" setup
must "the run removes the clone of the secrets" test ! -e /var/lib/ws/secrets
must "the run removes git's tokens' file" test ! -e "$tokens"
must "the run removes the /etc/ws/env that ws wrote" test ! -e /etc/ws/env
must "the run removes the /etc/ws/gh-token that ws wrote" test ! -e /etc/ws/gh-token
must "the run removes the guest's claude.env" test ! -e /etc/otelcol-contrib/claude.env
must "the run writes gh's login over the token of old" bash -c \
    "grep -qxF '    oauth_token: ws-git-proxy' ~/.config/gh/hosts.yml && ! grep -qF ci-old-token ~/.config/gh/hosts.yml"
must "root's git holds no credential program" bash -c "! git config --get-regexp '^credential[.]'"
must "the plan finds nothing due after the run" exits 0 setup --plan

# A tokens' file by hand stops the run, which keeps it and names its path.
(umask 077 && printf '# by hand\n' >"$tokens")
status=0
out=$(/usr/local/bin/ws ubuntu guest setup --in-place </dev/null 2>&1) || status=$?
must "a tokens' file by hand stops the run" test "$status" != 0
must "the refusal names the file" grep -qF "$tokens" <<<"$out"
must "the refused run keeps the file by hand" grep -qx '# by hand' "$tokens"
rm "$tokens"
must "the plan finds nothing due once it goes" exits 0 setup --plan
