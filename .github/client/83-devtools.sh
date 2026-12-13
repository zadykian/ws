#!/bin/bash
# devtools' tools, as a login shell finds them.

set -eo pipefail
# shellcheck source=.github/client-mise.sh
. .github/client-mise.sh

fail=0
go=$(locked go) || {
    echo "::error::the Mac's lock holds no go"
    exit 1
}
[ "$(readlink /usr/local/go)" = "$HOME/.local/share/mise/installs/go/$go" ] ||
    {
        echo "::error::/usr/local/go does not link to mise's Go $go"
        fail=1
    }
grep -qxF /usr/local/go/bin /etc/paths.d/ws ||
    {
        echo '::error::/etc/paths.d/ws does not name /usr/local/go/bin'
        fail=1
    }
# Asked from the home directory: in a module whose go.mod names a newer Go, go would fetch that
# toolchain and print its version, as it does in this clone.
goversion=$(cd "$HOME" && env -i HOME="$HOME" zsh -lc 'go version') || goversion=
if [ "$goversion" != "go version go$go darwin/arm64" ]; then
    echo "::error::a login shell's go prints '$goversion', not go$go darwin/arm64"
    fail=1
fi
for tool in gpg pinentry-mac ykman rg tokei tree pwgen; do
    env -i HOME="$HOME" zsh -lc "command -v $tool" | grep -qx "/opt/homebrew/bin/$tool" ||
        {
            echo "::error::a login shell's $tool is not Homebrew's in /opt/homebrew/bin"
            fail=1
        }
done
[ "$(stat -f '%Lp' ~/.gnupg)" = 700 ] ||
    {
        echo '::error::~/.gnupg is not at 0700'
        fail=1
    }
grep -qxF 'pinentry-program /opt/homebrew/bin/pinentry-mac' ~/.gnupg/gpg-agent.conf ||
    {
        echo '::error::gpg-agent.conf does not name pinentry-mac'
        fail=1
    }
exit "$fail"
