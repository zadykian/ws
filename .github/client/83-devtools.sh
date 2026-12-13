#!/bin/bash
# devtools' tools, as a login shell finds them.

set -eo pipefail

fail=0
[ "$(readlink /usr/local/go)" = "$HOME/.local/share/mise/installs/go/1.27.3" ] ||
    {
        echo "::error::/usr/local/go does not link to mise's Go 1.27.3"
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
case "$goversion" in
'go version go1.27.3 darwin/arm64') ;;
*)
    echo "::error::a login shell's go prints '$goversion', not go1.27.3 darwin/arm64"
    fail=1
    ;;
esac
for tool in gpg pinentry-mac ykman fd rg tokei tree pwgen; do
    env -i HOME="$HOME" zsh -lc "command -v $tool" | grep -qx "/opt/homebrew/bin/$tool" ||
        {
            echo "::error::a login shell's $tool is not Homebrew's in /opt/homebrew/bin"
            fail=1
        }
done
# jq is Apple's, as /etc/paths puts /usr/bin first (macos/roles/devtools/README.md#the-path). The
# shell reads the system's startup files alone, as the runner's own may put /opt/homebrew/bin first.
zdotdir=$(mktemp -d)
jq=$(env -i HOME="$HOME" ZDOTDIR="$zdotdir" zsh -lc 'command -v jq') || jq=
rmdir "$zdotdir"
[ "$jq" = /usr/bin/jq ] ||
    {
        echo "::error::a login shell's jq is '$jq', not Apple's /usr/bin/jq"
        fail=1
    }
# The guest's language servers that mise installs, each a program under the user's installs.
for tool in gopls postgres-language-server docker-language-server; do
    from=$(cd / && mise -C /opt/ws/macos which "$tool") || from=
    case "$from" in
    "$HOME"/.local/share/mise/installs/*) [ -x "$from" ] ;;
    *) false ;;
    esac ||
        {
            echo "::error::mise's $tool for /opt/ws is '$from', no program in the user's installs"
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
