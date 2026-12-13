#!/bin/bash
# The host job's check of devtools' .NET, run as root in main after setup. roslyn-language-server's
# own program must find that .NET with no DOTNET_ROOT.
set -euo pipefail

sdks=$(dotnet --list-sdks | cut -d ' ' -f 1 | tr '\n' ' ')
echo "SDKs: $sdks"
[ "$sdks" = "10.0.404 11.0.100 " ]
out=$(timeout 60 env -u DOTNET_ROOT /root/.dotnet/tools/roslyn-language-server 2>&1 || true)
head -n 3 <<<"$out"
case $out in *--stdio*) ;; *) exit 1 ;; esac
