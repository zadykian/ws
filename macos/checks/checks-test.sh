#!/bin/bash
# Tries the checks' functions against stand-ins for the Mac's tools, on the tree's real roles.
# CI's test job runs it. The checks themselves run on the Mac alone: macos/checks/README.md.
# shellcheck disable=SC2016 # each stand-in's body expands its variables when it runs, not here
set -uo pipefail

dir=${CHECKS_DIR:-$(cd "$(dirname "$0")" && pwd)}
tmp=$(mktemp -d)
mkdir -p "$tmp/bin" "$tmp/brew" "$tmp/home"
trap 'rm -rf "$tmp"' EXIT
export PATH="$tmp/bin:$PATH" HOME="$tmp/home"
export WS_TREE=${WS_TREE:-$dir/../..} WS_BREW=$tmp/brew
failed=0

# expect NAME WANT COMMAND... runs the command. WANT is ok for an exit status of 0, else fail.
expect() {
    local name=$1 want=$2 got=ok
    shift 2
    "$@" >"$tmp/out" 2>&1 || got=fail
    if [ "$got" != "$want" ]; then
        echo "checks-test: $name: wanted $want, got $got" >&2
        sed 's/^/    /' "$tmp/out" >&2
        failed=1
    fi
}

# Each case sources the script, which runs nothing then, in a shell of its own.
inside() {
    local script=$1
    shift
    (
        # shellcheck disable=SC1090 # the path is the test's variable
        . "$dir/$script"
        "$@"
    )
}

# stub NAME BODY writes a program that the scripts find first on the PATH.
stub() { printf '#!/bin/sh\n%s\n' "$2" >"$tmp/bin/$1" && chmod +x "$tmp/bin/$1"; }

# nofail NAME... runs a script's check, and succeeds where it ends with 0, prints an ok line and
# no FAIL line. A check that crashes, or that is not there, exits other than 0.
nofail() {
    local out
    out=$(inside "$@" 2>&1) || return 1
    grep -q '^ok ' <<<"$out" && ! grep -q '^FAIL' <<<"$out"
}
dies() {
    pass "a first check"
    # shellcheck disable=SC2154 # unset on purpose, so that set -u ends the check
    : "$no_such_variable"
}
expect "a check that dies under set -u" fail nofail setup.sh dies
expect "a check that is not there" fail nofail setup.sh check_none

# A new shell prints ZSH_OUT's file.
printf 'a new shell\n' >"$tmp/zsh-ok"
stub zsh 'cat "$ZSH_OUT"'
ZSH_OUT=$tmp/zsh-ok expect "a shell that asks nothing" ok nofail setup.sh check10
# oh-my-zsh's own lines, as its pinned commit prints them.
for ask in "[oh-my-zsh] Insecure completion-dependent directories detected:" \
    "[oh-my-zsh] Would you like to update? [Y/n] " \
    "[oh-my-zsh] It's time to update! You can do that by running \`omz update\`"; do
    printf '%s\n' "$(cat "$tmp/zsh-ok")" "$ask" >"$tmp/zsh-ask"
    ZSH_OUT=$tmp/zsh-ask expect "a shell that prints: $ask" fail nofail setup.sh check10
done

# shellcheck source=macos/checks/prefs-test.sh
. "$dir/prefs-test.sh"
# shellcheck source=macos/checks/sudo-test.sh
. "$dir/sudo-test.sh"

[ "$failed" -eq 0 ] || exit 1
echo "checks-test: ok"
