#!/bin/bash
# claude's settings case on either side, run as the user whose file it reads, after a bootstrap. The
# file holds each rule of the set SET, and each choice, a nested one too. It holds the days, and
# both caps on agents at CORES, the side's count of its cores
# (internal/claudecfg/README.md#the-merge). Run as `claude-settings-checks.sh SET CORES`.
set -euo pipefail

name=$1 cores=$2
files=$(cd "$(dirname "$0")/../internal/claudecfg/files/settings" && pwd)
# A choice is a path to a value other than an object. held.json's caps are a template's text, so
# the case reads their names from it and their value from CORES.
jq -e --slurpfile set "$files/permissions/$name.json" --slurpfile choices "$files/choices.json" \
    --slurpfile held "$files/held.json" --arg n "$cores" \
    '. as $f |
        (($set[0].permissions.allow // []) - ($f.permissions.allow // [])) == [] and
        (($set[0].permissions.deny // []) - ($f.permissions.deny // [])) == [] and
        $f.cleanupPeriodDays == $held[0].cleanupPeriodDays and
        ([$held[0].env | keys[] | $f.env[.]] | all(. == $n)) and
        ($choices[0] as $c | [$c | paths(type != "object")] |
            all(. as $p | ($f | getpath($p)) == ($c | getpath($p))))' \
    "$HOME/.claude/settings.json" >/dev/null
