#!/bin/bash
# delta's copy must be mise's, root's and 0755, and the wrapper the role's. lazygit must run
# through the wrapper and read its config where ws wrote it, and delta must render a diff.

set -eo pipefail
# shellcheck source=.github/client-mise.sh
. .github/client-mise.sh

fail=0
# error MESSAGE... prints an ::error:: line, and fails the case at its end.
error() {
    echo "::error::$*"
    fail=1
}

if from=$(cd / && mise -C /opt/ws/macos which delta); then
    cmp -s /usr/local/bin/delta "$from" || error "/usr/local/bin/delta is not mise's $from"
else
    error "mise has no delta for /opt/ws"
fi
# The wrapper is the role's template, rendered at the lock's lazygit.
template=macos/roles/lazygit/files/lazygit.tmpl
if pin=$(locked github:jesseduffield/lazygit); then
    want=$(awk -v tool='{{ tool "github:jesseduffield/lazygit" }}' -v pin="$pin" '
        (i = index($0, tool)) { $0 = substr($0, 1, i - 1) pin substr($0, i + length(tool)) } 1' "$template")
    [ "$(cat /usr/local/bin/lazygit)" = "$want" ] || error "/usr/local/bin/lazygit is not $template at lazygit $pin"
else
    error "the Mac's locks hold no lazygit"
fi
for path in /usr/local/bin/delta /usr/local/bin/lazygit; do
    owner=$(stat -f '%Su:%Sg %Lp' "$path") || {
        error "$path cannot be read"
        continue
    }
    [ "$owner" = "root:wheel 755" ] || error "$path is $owner, not root:wheel 755"
done

# The case's stdin is no terminal, so the wrapper passes straight to mise's lazygit.
if lazygit=$(cd / && mise -C /opt/ws/macos which lazygit); then
    [ "$(/usr/local/bin/lazygit --version </dev/null)" = "$("$lazygit" --version)" ] ||
        error "the wrapper runs no lazygit of mise's, $lazygit"
else
    error "mise has no lazygit for /opt/ws"
fi
config="$HOME/Library/Application Support/lazygit"
[ "$(/usr/local/bin/lazygit --print-config-dir </dev/null)" = "$config" ] ||
    error "lazygit reads its config elsewhere than $config, where ws writes it"
grep -qx '  openLink: open {{link}}' "$config/config.yml" ||
    error "$config/config.yml opens no link in the browser"

# git runs no pager outside a terminal, so the case pipes a diff to delta as lazygit does.
[ "$(command -v delta)" = /usr/local/bin/delta ] || error "delta on the PATH is not /usr/local/bin/delta"
git log -1 --patch --color=always | delta --dark --paging=never >/dev/null || error "delta fails on a diff"
exit "$fail"
