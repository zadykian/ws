#!/bin/bash
# The host job's cases of what a guest keeps of the secrets, as root in main
# (.github/workflows/README.md#the-host-job). A guest runs no secrets task: its run removes the
# files that its own task once wrote, but one by hand.
set -euo pipefail

export HOME=/root
# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

setup() { "$(dirname "$0")/warnings-check.sh" -- /usr/local/bin/ws ubuntu guest setup --in-place "$@" </dev/null; }
header='# Written by github.com/zadykian/ws, whose next run replaces any change made here.'
tokens=/etc/ws/git-tokens.toml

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
must "root's git holds no credential program" bash -c "! git config --get-regexp '^credential[.]'"
must "the plan finds nothing due after the run" exits 0 setup --plan

# A tokens' file by hand stops the run, and nothing is due once it goes.
(umask 077 && printf '# by hand\n' >"$tokens")
/usr/local/bin/ws ubuntu guest setup --in-place </dev/null >/dev/null 2>&1 || true
rm "$tokens"
must "the plan finds nothing due once it goes" exits 0 setup --plan
