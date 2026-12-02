#!/bin/bash
# The signoz job's steps (.github/workflows/ci.yml). It installs foundryctl, the release FOUNDRY
# for Linux on amd64, checked against FOUNDRY_SHA256. Then it forges the casting again, into an
# empty directory, and compares what it forged with the role's files.

set -e

bin="$RUNNER_TEMP/bin"
mkdir "$bin"
foundry=https://github.com/SigNoz/foundry/releases/download/v${FOUNDRY:?}
curl -fsSLo "$bin/foundry.tar.gz" "$foundry/foundry_linux_amd64.tar.gz"
printf '%s  %s\n' "${FOUNDRY_SHA256:?}" "$bin/foundry.tar.gz" | sha256sum -c -
tar -xzf "$bin/foundry.tar.gz" -C "$bin" --strip-components=2 foundry_linux_amd64/bin/foundryctl

forged="$RUNNER_TEMP/forged"
mkdir "$forged"
cp ubuntu/roles/signoz/casting.yaml "$forged"
# Without --no-ledger and --no-updater, foundryctl reports each command to SigNoz and asks
# GitHub for a newer release.
"$bin/foundryctl" forge --no-ledger --no-updater -f "$forged/casting.yaml" -p "$forged"
status=0
for file in "$forged"/*; do
    diff -r "ubuntu/roles/signoz/${file##*/}" "$file" || status=1
done
if [ "$status" -ne 0 ]; then
    echo '::error::foundryctl forges other files from casting.yaml: forge them again.'
    exit 1
fi
