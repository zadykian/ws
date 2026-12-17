# shellcheck shell=bash
# What the checks of the registry mirrors share: .github/registry-checks.sh,
# .github/registry-cache-checks.sh and ubuntu/checks/checks-test.sh source it and never run it. A
# probe that runs under bash -c needs declare -f of it.

# answers PORT holds where the registry at PORT answers.
answers() { curl --silent --fail --max-time 2 --output /dev/null "http://127.0.0.1:$1/v2/"; }

# hits_in prints the sum of the hits that the counters of /debug/vars hold.
hits_in() { printf '%s\n' "$1" | grep -oiE '"hits": *[0-9]+' | grep -oE '[0-9]+' | awk '{ s += $1 } END { print s + 0 }'; }
