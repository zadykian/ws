#!/bin/bash
# The host job's check of devtools' .NET, run as root in main after setup. roslyn-language-server's
# own program must find that .NET with no DOTNET_ROOT.
set -euo pipefail

# The SDKs that devtools' archives pin, in the order and form that dotnet lists them.
want=$(awk '/^\[\[tree\..*\.archive\]\]$/ { a = 1; next } /^\[/ { a = 0 }
    a && /^version = / { gsub(/"/, "", $3); print $3 }' /opt/ws/ubuntu/roles/devtools/units.toml.tmpl |
    sort -t. -k1,1n -k2,2n -k3,3n | tr '\n' ' ')
sdks=$(dotnet --list-sdks | cut -d ' ' -f 1 | tr '\n' ' ')
echo "SDKs: $sdks, want $want"
[ -n "$want" ] && [ "$sdks" = "$want" ]
out=$(timeout 60 env -u DOTNET_ROOT /root/.dotnet/tools/roslyn-language-server 2>&1 || true)
head -n 3 <<<"$out"
case $out in *--stdio*) ;; *) exit 1 ;; esac
