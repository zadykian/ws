#!/bin/bash
# dotnet's SDKs, root's, on a login shell's PATH, and the user's roslyn-language-server.

set -eo pipefail

fail=0
# The SDKs that the role's link to internal/dotnet/sdks.toml pins, in the order and form that dotnet
# lists them.
want=$(awk '/^\[\[sdk\]\]$/ { a = 1; next } /^\[/ { a = 0 }
    a && /^version = / { gsub(/"/, "", $3); print $3 }' /opt/ws/macos/roles/dotnet/files/sdks.toml |
    sort -t. -k1,1n -k2,2n -k3,3n | tr '\n' ' ')
sdks=$(/usr/local/share/dotnet/dotnet --list-sdks | cut -d ' ' -f 1 | tr '\n' ' ')
[ -n "$want" ] && [ "$sdks" = "$want" ] ||
    {
        echo "::error::dotnet lists the SDKs '$sdks'; want '$want' alone"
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
