#!/bin/bash
# updates' units, read as the user after 28's run.

set -eo pipefail

fail=0
[ "$(defaults read /Library/Preferences/com.apple.commerce AutoUpdate)" = 0 ] ||
    {
        echo "::error::the App Store's AutoUpdate is not 0"
        fail=1
    }
exit "$fail"
