#!/bin/bash
# power's unit, read as the user. The display's timer read 10 before setup, so its 0 is the unit's.

set -eo pipefail

pmset -g custom | awk '/^AC Power:/ {ac = 1; next} /^[^ ]/ {ac = 0} ac && $1 == "displaysleep" && $2 == 0 {found = 1} END {exit !found}' ||
    {
        echo '::error::pmset -g custom does not show displaysleep 0 under AC Power'
        exit 1
    }
