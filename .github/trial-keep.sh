#!/bin/bash
# Trial of #1930 alone: copies /root/trial to $1 for the artifact, each value of the secrets'
# cases and the job's token replaced by ****. The list of values stays behind.
set -uo pipefail
dest=${1:?usage: trial-keep.sh DIR}
mkdir -p "$dest"
[ -d /root/trial ] || exit 0
values=$(mktemp)
{
    cat /root/trial/.redact 2>/dev/null
    printf '%s\n' "${WS_CI_TOKEN:-}"
} | grep -v '^$' >"$values" || true
for f in /root/trial/*; do
    [ -f "$f" ] || continue
    python3 -I -c '
import sys
values = [v for v in open(sys.argv[1]).read().split("\n") if v]
text = open(sys.argv[2], errors="replace").read()
for v in values:
    text = text.replace(v, "****")
open(sys.argv[3], "w").write(text)
' "$values" "$f" "$dest/$(basename "$f")"
done
rm -f "$values"
chown -R "$(stat -c %u:%g "$(dirname "$dest")")" "$dest"
ls -la "$dest"
