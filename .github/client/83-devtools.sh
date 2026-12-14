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
node=$(locked node) || {
    echo "::error::the Mac's lock holds no node"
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
# The npm servers of the guest's lock, which npm ci put in the user's home under mise's Node.
servers=$HOME/.local/lib/language-servers
for tool in vscode-html-language-server docker-langserver; do
    [ -x "$servers/node_modules/.bin/$tool" ] ||
        {
            echo "::error::npm ci put no $tool in $servers"
            fail=1
        }
done
(cd "$servers" && shasum -a 256 -c -s node_modules/.ws-sha256) ||
    {
        echo "::error::$servers/node_modules/.ws-sha256 does not hold the sums of its two files"
        fail=1
    }
# Each server starts by `env node`: a login shell's node is the link to mise's locked Node, from
# the system's startup files alone. With no stream named, a server stops on an error that names
# --stdio; perl's alarm bounds it, as macOS has no timeout.
zdotdir=$(mktemp -d)
shellnode=$(env -i HOME="$HOME" ZDOTDIR="$zdotdir" zsh -lc 'command -v node; node --version' | tr '\n' ' ') || shellnode=
[ "$shellnode" = "/usr/local/bin/node v$node " ] ||
    {
        echo "::error::a login shell's node is '$shellnode', not mise's v$node by /usr/local/bin/node"
        fail=1
    }
for tool in vscode-html-language-server docker-langserver; do
    out=$(env -i HOME="$HOME" ZDOTDIR="$zdotdir" \
        zsh -lc "perl -e 'alarm 60; exec @ARGV' '$servers/node_modules/.bin/$tool' </dev/null 2>&1") || true
    case $out in
    *--stdio*) ;;
    *)
        echo "::error::$tool did not start under a login shell's PATH: $(head -n 1 <<<"$out")"
        fail=1
        ;;
    esac
done
rmdir "$zdotdir"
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
