#!/bin/bash
# The runner holds no gh login and no browser, so the units that ask GitHub are off by the fact
# .VM. Their command still runs by hand: with no login, the login's check must fail at once, as it
# reads the login alone and asks no person.

set -eo pipefail

fail=0
error() {
    echo "::error::$*"
    fail=1
}

for unit in state/gh-login state/gh-auth-key state/gh-sign-key; do
    out=$(cd /opt/ws && ws unit read "$unit" 2>&1) || true
    printf '%s\n' "$out" | grep -qF 'off on this machine' || {
        printf '%s\n' "$out"
        error "ws unit read did not say that $unit is off on this machine"
    }
done
start=$SECONDS
out=$(ws macos git login --check 2>&1 </dev/null) && error 'ws macos git login --check passes with no login'
printf '%s\n' "$out"
took=$((SECONDS - start))
[ "$took" -lt 40 ] || error "ws macos git login --check took $took seconds, past its deadline"
exit "$fail"
