#!/bin/bash
# dotnet's SDKs, root's, on a login shell's PATH.

set -eo pipefail

fail=0
# The SDKs that the role's archives pin, in the order and form that dotnet lists them.
want=$(awk '/^\[\[tree\..*\.archive\]\]$/ { a = 1; next } /^\[/ { a = 0 }
    a && /^version = / { gsub(/"/, "", $3); print $3 }' /opt/ws/macos/roles/dotnet/units.toml.tmpl |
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
exit "$fail"
