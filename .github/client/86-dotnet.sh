#!/bin/bash
# dotnet's SDKs, root's, on a login shell's PATH, and the user's roslyn-language-server.

set -eo pipefail

fail=0
sdks=$(/usr/local/share/dotnet/dotnet --list-sdks | cut -d ' ' -f 1 | tr '\n' ' ')
[ "$sdks" = '10.0.404 11.0.100 ' ] ||
    {
        echo "::error::dotnet lists the SDKs '$sdks'; want 10.0.404 and 11.0.100 alone"
        fail=1
    }
[ "$(stat -f '%u' /usr/local/share/dotnet/dotnet)" = 0 ] ||
    {
        echo '::error::/usr/local/share/dotnet/dotnet is not root'"'"'s'
        fail=1
    }
[ "$(cat /etc/paths.d/dotnet)" = /usr/local/share/dotnet ] ||
    {
        echo '::error::/etc/paths.d/dotnet does not name /usr/local/share/dotnet'
        fail=1
    }
# C#'s language server, the user's .NET tool, must find .NET in /usr/local/share/dotnet with no
# DOTNET_ROOT: with no argument, it prints a usage that names --stdio. perl's alarm bounds it, as
# macOS has no timeout.
out=$(env -u DOTNET_ROOT perl -e 'alarm 60; exec @ARGV' "$HOME/.dotnet/tools/roslyn-language-server" \
    </dev/null 2>&1) || true
case $out in
*--stdio*) ;;
*)
    echo "::error::~/.dotnet/tools/roslyn-language-server did not start: $(head -n 1 <<<"$out")"
    fail=1
    ;;
esac
exit "$fail"
